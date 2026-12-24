package player

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func TestAudioSessionGatesPlaybackUntilActive(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	readyCh := make(chan struct{}, 4)

	var mu sync.Mutex
	var ops []audioSessionOp

	coord := newAudioSessionCoordinator(func(op audioSessionOp, musicMode bool) error {
		mu.Lock()
		ops = append(ops, op)
		mu.Unlock()
		if op == audioSessionOpActivate {
			close(started)
			<-release
		}
		return nil
	}, func() {
		readyCh <- struct{}{}
	}, 50*time.Millisecond)
	defer coord.Close()

	if coord.CanStartPlayback(false) {
		t.Fatal("CanStartPlayback(false) = true before activation")
	}
	coord.RequestActive(false, false)
	<-started

	// While AVAudioSession activation is still running on the worker goroutine,
	// AVPlayer.setRate(nonzero) must stay gated.
	if coord.CanStartPlayback(false) {
		t.Fatal("CanStartPlayback(false) = true while activation is in flight")
	}

	close(release)
	select {
	case <-readyCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for onReady callback")
	}

	if !coord.CanStartPlayback(false) {
		t.Fatal("CanStartPlayback(false) = false after activation completed")
	}
	if !coord.Active() {
		t.Fatal("Active() = false after activation completed")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(ops) != 1 || ops[0] != audioSessionOpActivate {
		t.Fatalf("ops = %v, want [activate]", ops)
	}
}

func TestAudioSessionRapidPreviewToFullscreenCancelsDeactivate(t *testing.T) {
	readyCh := make(chan struct{}, 8)
	var mu sync.Mutex
	var ops []audioSessionOp

	coord := newAudioSessionCoordinator(func(op audioSessionOp, _ bool) error {
		mu.Lock()
		ops = append(ops, op)
		mu.Unlock()
		return nil
	}, func() {
		readyCh <- struct{}{}
	}, 120*time.Millisecond)
	defer coord.Close()

	// Preview activates audio session.
	coord.RequestActive(false, false)
	select {
	case <-readyCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for preview activation")
	}

	// Preview(false) immediately followed by Fullscreen/Open activation must cancel
	// pending deactivation and NEVER emit NotifyOthersOnDeactivation.
	coord.RequestDeactivate(false)
	time.Sleep(20 * time.Millisecond)
	coord.RequestActive(false, false)

	// Wait longer than deactivateDelay to confirm no stray deactivation fired.
	time.Sleep(200 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	for _, op := range ops {
		if op == audioSessionOpDeactivate {
			t.Fatalf("unexpected deactivate during rapid preview->fullscreen transition: %v", ops)
		}
	}
	if !coord.Active() {
		t.Fatal("session should remain active after cancelled deactivation")
	}
}

func TestAudioSessionIdleDeactivatesAfterDelay(t *testing.T) {
	readyCh := make(chan struct{}, 4)
	deactivated := make(chan struct{}, 4)

	coord := newAudioSessionCoordinator(func(op audioSessionOp, _ bool) error {
		if op == audioSessionOpDeactivate {
			deactivated <- struct{}{}
		}
		return nil
	}, func() {
		readyCh <- struct{}{}
	}, 40*time.Millisecond)
	defer coord.Close()

	coord.RequestActive(false, false)
	<-readyCh
	coord.RequestDeactivate(false)

	select {
	case <-deactivated:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for idle deactivation")
	}
	// Give worker a moment to clear active state after apply returns.
	deadline := time.Now().Add(time.Second)
	for coord.Active() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if coord.Active() {
		t.Fatal("Active() = true after idle deactivation")
	}
}

func TestAudioSessionMusicModeSwitchGatesPlayback(t *testing.T) {
	readyCh := make(chan struct{}, 8)
	musicStarted := make(chan struct{})
	musicRelease := make(chan struct{})

	coord := newAudioSessionCoordinator(func(op audioSessionOp, musicMode bool) error {
		if op == audioSessionOpActivate && musicMode {
			close(musicStarted)
			<-musicRelease
		}
		return nil
	}, func() {
		readyCh <- struct{}{}
	}, 40*time.Millisecond)
	defer coord.Close()

	// Start in MoviePlayback mode.
	coord.RequestActive(false, false)
	<-readyCh
	if !coord.CanStartPlayback(false) {
		t.Fatal("MoviePlayback mode should be ready")
	}
	// Switching to musicMode must gate until setCategory(Default)+setActive completes.
	if coord.CanStartPlayback(true) {
		t.Fatal("CanStartPlayback(true) = true before musicMode activation")
	}
	coord.RequestActive(true, false)
	<-musicStarted
	if coord.CanStartPlayback(true) {
		t.Fatal("CanStartPlayback(true) = true while musicMode activation is in flight")
	}
	close(musicRelease)
	select {
	case <-readyCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for musicMode activation")
	}
	if !coord.CanStartPlayback(true) {
		t.Fatal("CanStartPlayback(true) = false after musicMode activation")
	}
}

func TestAudioSessionActivationErrorDoesNotMarkActiveOrDeadlock(t *testing.T) {
	readyCh := make(chan struct{}, 8)
	deactCh := make(chan struct{}, 4)
	var mu sync.Mutex
	attempts := 0

	coord := newAudioSessionCoordinator(func(op audioSessionOp, _ bool) error {
		if op == audioSessionOpDeactivate {
			deactCh <- struct{}{}
			return nil
		}
		if op != audioSessionOpActivate {
			return nil
		}
		mu.Lock()
		attempts++
		n := attempts
		mu.Unlock()
		if n == 1 || n == 3 {
			return errors.New("AVAudioSession error -50")
		}
		return nil
	}, func() {
		readyCh <- struct{}{}
	}, 40*time.Millisecond)
	defer coord.Close()

	coord.RequestActive(false, false)
	select {
	case <-readyCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for onReady after activation error")
	}
	if coord.Active() {
		t.Fatal("Active() = true after failed activation; must remain false")
	}
	if !coord.CanStartPlayback(false) {
		t.Fatal("CanStartPlayback(false) must unblock after failed attempt to prevent playback deadlock")
	}

	// Next explicit activation must retry since Active() is false.
	coord.RequestActive(false, false)
	select {
	case <-readyCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for retry activation")
	}
	if !coord.Active() {
		t.Fatal("Active() = false after successful retry activation")
	}

	// Failed forced reactivation after a prior active session must clear Active()
	// so the next normal RequestActive retries rather than skipping.
	coord.RequestActive(false, true)
	select {
	case <-readyCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for failed forced reactivation")
	}
	if coord.Active() {
		t.Fatal("Active() = true after failed forced reactivation; must clear stale active")
	}
	coord.RequestDeactivate(true)
	select {
	case <-deactCh:
	case <-time.After(2 * time.Second):
		t.Fatal("RequestDeactivate(true) skipped after failed forced reactivation")
	}
	coord.RequestActive(false, false)
	select {
	case <-readyCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for activation retry after failed force")
	}
	if !coord.Active() {
		t.Fatal("Active() = false after successful post-force retry")
	}
	mu.Lock()
	gotAttempts := attempts
	mu.Unlock()
	if gotAttempts != 4 {
		t.Fatalf("attempts = %d, want 4", gotAttempts)
	}
}
