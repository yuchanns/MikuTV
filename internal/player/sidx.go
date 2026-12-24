package player

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"

	"github.com/yuchanns/MikuTV/internal/provider"
)

type fragment struct {
	provider.PlaybackRange
	duration float64
}

// segmentIndex returns the leaf references as absolute byte ranges. An index
// response can also contain other top-level boxes before or after the sidx.
func segmentIndex(data []byte, start int64) ([]fragment, error) {
	invalid := errors.New("invalid fragmented media index")
	for offset := 0; len(data)-offset >= 8; {
		box := data[offset:]
		size, header := uint64(binary.BigEndian.Uint32(box)), 8
		switch size {
		case 0:
			size = uint64(len(box))
		case 1:
			if len(box) < 16 {
				return nil, invalid
			}
			size, header = binary.BigEndian.Uint64(box[8:]), 16
		}
		if size < uint64(header) || size > uint64(len(box)) {
			return nil, invalid
		}
		end := offset + int(size)
		if string(box[4:8]) != "sidx" {
			offset = end
			continue
		}
		body := box[header:size]
		if len(body) < 24 {
			return nil, invalid
		}
		scale := binary.BigEndian.Uint32(body[8:])
		var first uint64
		var entries []byte
		switch body[0] {
		case 0:
			first, entries = uint64(binary.BigEndian.Uint32(body[16:])), body[22:]
		case 1:
			if len(body) < 32 {
				return nil, invalid
			}
			first, entries = binary.BigEndian.Uint64(body[20:]), body[30:]
		default:
			return nil, invalid
		}
		count := int(binary.BigEndian.Uint16(entries))
		entries = entries[2:]
		if scale == 0 || count == 0 || len(entries) != count*12 ||
			start > math.MaxInt64-int64(end) || first > uint64(math.MaxInt64-start-int64(end)) {
			return nil, invalid
		}
		position := start + int64(end) + int64(first)
		fragments := make([]fragment, 0, count)
		for index := 0; index < count; index++ {
			size := binary.BigEndian.Uint32(entries[index*12:])
			duration := binary.BigEndian.Uint32(entries[index*12+4:])
			if size>>31 != 0 || size == 0 || duration == 0 || int64(size) > math.MaxInt64-position {
				return nil, invalid
			}
			last := position + int64(size) - 1
			fragments = append(fragments, fragment{provider.PlaybackRange{First: position, Last: last}, float64(duration) / float64(scale)})
			position = last + 1
		}
		return fragments, nil
	}
	return nil, invalid
}

// Color information stays in the original init bytes. The HLS manifest also
// signals the transfer function so AVFoundation can pick the display criteria.
func videoRange(init []byte, codec string) string {
	if rangeName := colrVideoRange(init); rangeName != "" {
		return rangeName
	}
	if rangeName := hvccVideoRange(init); rangeName != "" {
		return rangeName
	}
	if bytes.HasPrefix([]byte(codec), []byte("dvh")) ||
		bytes.Contains(init, []byte("dvcC")) || bytes.Contains(init, []byte("dvvC")) {
		return "PQ"
	}
	return "SDR"
}

func transferVideoRange(transfer uint16) string {
	switch transfer {
	case 16:
		return "PQ"
	case 18:
		return "HLG"
	case 0, 2:
		// Unspecified; keep inspecting codec configuration boxes.
		return ""
	default:
		return "SDR"
	}
}

func colrVideoRange(init []byte) string {
	for _, tag := range []struct {
		marker []byte
		minLen int
	}{
		{[]byte("colrnclx"), 15},
		{[]byte("colrnclc"), 14},
	} {
		if i := bytes.Index(init, tag.marker); i >= 0 && len(init)-i >= tag.minLen {
			if rangeName := transferVideoRange(binary.BigEndian.Uint16(init[i+10:])); rangeName != "" {
				return rangeName
			}
		}
	}
	return ""
}

func hvccVideoRange(init []byte) string {
	i := bytes.Index(init, []byte("hvcC"))
	if i < 4 {
		return ""
	}
	boxSize := int(binary.BigEndian.Uint32(init[i-4 : i]))
	if boxSize < 31 || i-4+boxSize > len(init) {
		return ""
	}
	body := init[i+4 : i-4+boxSize]
	if len(body) < 23 || body[0] != 1 {
		return ""
	}
	arrays := int(body[22])
	cursor := 23
	for a := 0; a < arrays && cursor+3 <= len(body); a++ {
		nalType := body[cursor] & 0x3f
		nalCount := int(binary.BigEndian.Uint16(body[cursor+1 : cursor+3]))
		cursor += 3
		for n := 0; n < nalCount && cursor+2 <= len(body); n++ {
			nalLen := int(binary.BigEndian.Uint16(body[cursor : cursor+2]))
			cursor += 2
			if cursor+nalLen > len(body) {
				return ""
			}
			nal := body[cursor : cursor+nalLen]
			cursor += nalLen
			if nalType == 33 && len(nal) > 2 {
				if transfer, ok := hevcSPSTransfer(nal[2:]); ok {
					return transferVideoRange(transfer)
				}
			}
		}
	}
	return ""
}

type bitReader struct {
	data []byte
	pos  int
}

func stripEmulationPrevention(src []byte) []byte {
	out := make([]byte, 0, len(src))
	zeros := 0
	for _, b := range src {
		if zeros == 2 && b == 0x03 {
			zeros = 0
			continue
		}
		if b == 0 {
			zeros++
		} else {
			zeros = 0
		}
		out = append(out, b)
	}
	return out
}

func (r *bitReader) bits(n int) (uint32, bool) {
	if n < 0 || n > 32 || r.pos+n > len(r.data)*8 {
		return 0, false
	}
	var out uint32
	for range n {
		out = (out << 1) | uint32((r.data[r.pos>>3]>>(7-(r.pos&7)))&1)
		r.pos++
	}
	return out, true
}

func (r *bitReader) skip(n int) bool {
	if n < 0 || r.pos+n > len(r.data)*8 {
		return false
	}
	r.pos += n
	return true
}

func (r *bitReader) ue() (uint32, bool) {
	zeros := 0
	for {
		b, ok := r.bits(1)
		if !ok {
			return 0, false
		}
		if b == 1 {
			break
		}
		zeros++
		if zeros > 31 {
			return 0, false
		}
	}
	if zeros == 0 {
		return 0, true
	}
	rest, ok := r.bits(zeros)
	if !ok {
		return 0, false
	}
	return (uint32(1)<<zeros - 1) + rest, true
}

// hevcSPSTransfer parses ITU-T H.265 seq_parameter_set_rbsp up to VUI
// colour_description transfer_characteristics.
func hevcSPSTransfer(spsPayload []byte) (uint16, bool) {
	r := bitReader{data: stripEmulationPrevention(spsPayload)}
	if !r.skip(4) {
		return 0, false
	}
	maxSubLayers, ok := r.bits(3)
	if !ok || !r.skip(1) || !r.skip(96) {
		return 0, false
	}
	var subProf, subLevel [8]bool
	for i := 0; i < int(maxSubLayers); i++ {
		p, ok1 := r.bits(1)
		l, ok2 := r.bits(1)
		if !ok1 || !ok2 {
			return 0, false
		}
		subProf[i], subLevel[i] = p != 0, l != 0
	}
	if maxSubLayers > 0 && !r.skip((8-int(maxSubLayers))*2) {
		return 0, false
	}
	for i := 0; i < int(maxSubLayers); i++ {
		if subProf[i] && !r.skip(88) {
			return 0, false
		}
		if subLevel[i] && !r.skip(8) {
			return 0, false
		}
	}
	if _, ok := r.ue(); !ok {
		return 0, false
	}
	chroma, ok := r.ue()
	if !ok {
		return 0, false
	}
	if chroma == 3 && !r.skip(1) {
		return 0, false
	}
	if _, ok := r.ue(); !ok {
		return 0, false
	}
	if _, ok := r.ue(); !ok {
		return 0, false
	}
	confWindow, ok := r.bits(1)
	if !ok {
		return 0, false
	}
	if confWindow != 0 {
		for range 4 {
			if _, ok := r.ue(); !ok {
				return 0, false
			}
		}
	}
	if _, ok := r.ue(); !ok {
		return 0, false
	}
	if _, ok := r.ue(); !ok {
		return 0, false
	}
	log2MaxPocMinus4, ok := r.ue()
	if !ok || log2MaxPocMinus4 > 12 {
		return 0, false
	}
	subOrdering, ok := r.bits(1)
	if !ok {
		return 0, false
	}
	start := int(maxSubLayers)
	if subOrdering != 0 {
		start = 0
	}
	for i := start; i <= int(maxSubLayers); i++ {
		for range 3 {
			if _, ok := r.ue(); !ok {
				return 0, false
			}
		}
	}
	for range 6 {
		if _, ok := r.ue(); !ok {
			return 0, false
		}
	}
	scalingEnabled, ok := r.bits(1)
	if !ok {
		return 0, false
	}
	if scalingEnabled != 0 {
		scalingPresent, ok := r.bits(1)
		if !ok {
			return 0, false
		}
		if scalingPresent != 0 && !skipHEVCScalingList(&r) {
			return 0, false
		}
	}
	if !r.skip(2) {
		return 0, false
	}
	pcmEnabled, ok := r.bits(1)
	if !ok {
		return 0, false
	}
	if pcmEnabled != 0 {
		if !r.skip(8) {
			return 0, false
		}
		if _, ok := r.ue(); !ok {
			return 0, false
		}
		if _, ok := r.ue(); !ok {
			return 0, false
		}
		if !r.skip(1) {
			return 0, false
		}
	}
	numShortTerm, ok := r.ue()
	if !ok || numShortTerm > 64 {
		return 0, false
	}
	numDeltaPocs := make([]int, numShortTerm)
	for i := 0; i < int(numShortTerm); i++ {
		count, ok := parseHEVCShortTermRPS(&r, i, numDeltaPocs)
		if !ok {
			return 0, false
		}
		numDeltaPocs[i] = count
	}
	longTermPresent, ok := r.bits(1)
	if !ok {
		return 0, false
	}
	if longTermPresent != 0 {
		numLongTerm, ok := r.ue()
		if !ok || numLongTerm > 32 {
			return 0, false
		}
		pocBits := int(log2MaxPocMinus4) + 4
		for i := 0; i < int(numLongTerm); i++ {
			if !r.skip(pocBits + 1) {
				return 0, false
			}
		}
	}
	if !r.skip(2) {
		return 0, false
	}
	vuiPresent, ok := r.bits(1)
	if !ok || vuiPresent == 0 {
		return 0, false
	}
	aspectPresent, ok := r.bits(1)
	if !ok {
		return 0, false
	}
	if aspectPresent != 0 {
		idc, ok := r.bits(8)
		if !ok {
			return 0, false
		}
		if idc == 255 && !r.skip(32) {
			return 0, false
		}
	}
	overscanPresent, ok := r.bits(1)
	if !ok {
		return 0, false
	}
	if overscanPresent != 0 && !r.skip(1) {
		return 0, false
	}
	videoSignalPresent, ok := r.bits(1)
	if !ok || videoSignalPresent == 0 {
		return 0, false
	}
	if !r.skip(4) {
		return 0, false
	}
	colourDescPresent, ok := r.bits(1)
	if !ok || colourDescPresent == 0 {
		return 0, false
	}
	if !r.skip(8) {
		return 0, false
	}
	transfer, ok := r.bits(8)
	if !ok {
		return 0, false
	}
	return uint16(transfer), true
}

func skipHEVCScalingList(r *bitReader) bool {
	for sizeID := 0; sizeID < 4; sizeID++ {
		step := 1
		if sizeID == 3 {
			step = 3
		}
		for matrixID := 0; matrixID < 6; matrixID += step {
			predMode, ok := r.bits(1)
			if !ok {
				return false
			}
			if predMode == 0 {
				if _, ok := r.ue(); !ok {
					return false
				}
				continue
			}
			coefNum := min(64, 1<<(4+(sizeID<<1)))
			if sizeID > 1 {
				if _, ok := r.ue(); !ok {
					return false
				}
			}
			for range coefNum {
				if _, ok := r.ue(); !ok {
					return false
				}
			}
		}
	}
	return true
}

func parseHEVCShortTermRPS(r *bitReader, idx int, prevDelta []int) (int, bool) {
	interPred := uint32(0)
	if idx != 0 {
		var ok bool
		interPred, ok = r.bits(1)
		if !ok {
			return 0, false
		}
	}
	if interPred != 0 {
		if !r.skip(1) {
			return 0, false
		}
		if _, ok := r.ue(); !ok {
			return 0, false
		}
		refCount := prevDelta[idx-1]
		count := 0
		for j := 0; j <= refCount; j++ {
			used, ok := r.bits(1)
			if !ok {
				return 0, false
			}
			if used != 0 {
				count++
			} else {
				useDelta, ok := r.bits(1)
				if !ok {
					return 0, false
				}
				if useDelta != 0 {
					count++
				}
			}
		}
		return count, true
	}
	neg, ok1 := r.ue()
	pos, ok2 := r.ue()
	if !ok1 || !ok2 || neg > 16 || pos > 16 {
		return 0, false
	}
	for range neg {
		if _, ok := r.ue(); !ok || !r.skip(1) {
			return 0, false
		}
	}
	for range pos {
		if _, ok := r.ue(); !ok || !r.skip(1) {
			return 0, false
		}
	}
	return int(neg + pos), true
}

// audioChannels inspects an MP4 audio initialization segment to determine the
// HLS RFC 8216 CHANNELS attribute (e.g. "2", "6", "16/JOC") before AVPlayer
// probes the first audio init segment. Returns "" if unknown.
func audioChannels(init []byte, codec string) string {
	if len(init) < 11 {
		return ""
	}
	if ch := dec3Channels(init); ch != "" {
		return ch
	}
	if ch := dac3Channels(init); ch != "" {
		return ch
	}
	if ch := esdsChannels(init); ch != "" {
		return ch
	}
	return sampleEntryChannels(init, codec)
}

var ac3AcmodChannels = [8]int{2, 1, 2, 3, 3, 4, 4, 5}

// ETSI TS 102 366 Annex F.4.1 Table F.4.1: 9-bit chan_loc bitmask for E-AC-3 dependent substreams.
// Bits 0..8: Lc/Rc(2), Lrs/Rrs(2), Cs(1), Ts(1), Lsd/Rsd(2), Lw/Rw(2), Lvh/Rvh(2), Cvh(1), LFE2(1).
var ec3ChanLocChannels = [9]int{2, 2, 1, 1, 2, 2, 2, 1, 1}

func dec3Channels(init []byte) string {
	i := bytes.Index(init, []byte("dec3"))
	if i < 4 {
		return ""
	}
	boxSize := int(binary.BigEndian.Uint32(init[i-4 : i]))
	if boxSize < 13 || i-4+boxSize > len(init) {
		return ""
	}
	body := init[i+4 : i-4+boxSize]
	if len(body) < 5 {
		return ""
	}
	numIndSub := int(body[1] & 0x07)
	cursor := 2
	totalChannels := 0
	for sub := 0; sub <= numIndSub; sub++ {
		if cursor+3 > len(body) {
			return ""
		}
		b0, b1, b2 := body[cursor], body[cursor+1], body[cursor+2]
		_ = b0
		acmod := (b1 >> 1) & 0x07
		lfeon := int(b1 & 0x01)
		numDepSub := (b2 >> 1) & 0x0f
		cursor += 3
		if sub == 0 {
			totalChannels = ac3AcmodChannels[acmod] + lfeon
		}
		if numDepSub > 0 {
			if cursor+1 > len(body) {
				break
			}
			if sub == 0 {
				chanLoc := (uint16(b2&0x01) << 8) | uint16(body[cursor])
				for bit, count := range ec3ChanLocChannels {
					if chanLoc&(1<<uint(bit)) != 0 {
						totalChannels += count
					}
				}
			}
			cursor++
		}
	}
	if totalChannels <= 0 {
		return ""
	}
	// ETSI TS 102 366 Annex F.6: trailing byte bit 0 indicates EC3 extension type A (JOC / Atmos),
	// followed by complexity_index_type_a (e.g. 16 for 16/JOC per Apple's HLS Authoring Spec).
	if cursor+2 <= len(body) && (body[cursor]&0x01) != 0 {
		jocChannels := int(body[cursor+1])
		if jocChannels <= 0 {
			jocChannels = totalChannels
		}
		return formatChannelCount(jocChannels) + "/JOC"
	}
	return formatChannelCount(totalChannels)
}

func dac3Channels(init []byte) string {
	i := bytes.Index(init, []byte("dac3"))
	if i < 4 {
		return ""
	}
	boxSize := int(binary.BigEndian.Uint32(init[i-4 : i]))
	if boxSize < 11 || i-4+boxSize > len(init) {
		return ""
	}
	body := init[i+4 : i-4+boxSize]
	if len(body) < 3 {
		return ""
	}
	acmod := (body[1] >> 3) & 0x07
	lfeon := int((body[1] >> 2) & 0x01)
	ch := ac3AcmodChannels[acmod] + lfeon
	if ch <= 0 {
		return ""
	}
	return formatChannelCount(ch)
}

func esdsChannels(init []byte) string {
	i := bytes.Index(init, []byte("esds"))
	if i < 4 {
		return ""
	}
	boxSize := int(binary.BigEndian.Uint32(init[i-4 : i]))
	if boxSize < 16 || i-4+boxSize > len(init) {
		return ""
	}
	// Skip 4-byte version+flags of FullBox esds.
	body := init[i+8 : i-4+boxSize]
	asc := findMP4Descriptor(body, 0x05)
	if len(asc) < 2 {
		return ""
	}
	r := bitReader{data: asc}
	aot, ok := r.bits(5)
	if !ok {
		return ""
	}
	if aot == 31 {
		if !r.skip(6) {
			return ""
		}
	}
	freqIdx, ok := r.bits(4)
	if !ok {
		return ""
	}
	if freqIdx == 15 {
		if !r.skip(24) {
			return ""
		}
	}
	chCfg, ok := r.bits(4)
	if !ok {
		return ""
	}
	switch {
	case chCfg >= 1 && chCfg <= 6:
		return formatChannelCount(int(chCfg))
	case chCfg == 7:
		return "8"
	default:
		return ""
	}
}

func findMP4Descriptor(data []byte, wantTag byte) []byte {
	for pos := 0; pos < len(data); {
		tag := data[pos]
		pos++
		length := 0
		for range 4 {
			if pos >= len(data) {
				return nil
			}
			b := data[pos]
			pos++
			length = (length << 7) | int(b&0x7f)
			if b&0x80 == 0 {
				break
			}
		}
		if length < 0 || pos+length > len(data) {
			return nil
		}
		payload := data[pos : pos+length]
		if tag == wantTag {
			return payload
		}
		switch tag {
		case 0x03: // ES_DescrTag
			if len(payload) >= 3 {
				flags := payload[2]
				off := 3
				if flags&0x80 != 0 {
					off += 2
				}
				if flags&0x40 != 0 && off < len(payload) {
					off += 1 + int(payload[off])
				}
				if flags&0x20 != 0 {
					off += 2
				}
				if off < len(payload) {
					if found := findMP4Descriptor(payload[off:], wantTag); found != nil {
						return found
					}
				}
			}
		case 0x04: // DecoderConfigDescrTag
			if len(payload) > 13 {
				if found := findMP4Descriptor(payload[13:], wantTag); found != nil {
					return found
				}
			}
		}
		pos += length
	}
	return nil
}

func sampleEntryChannels(init []byte, _ string) string {
	for _, tag := range [][]byte{[]byte("mp4a"), []byte("ec-3"), []byte("ac-3"), []byte("Opus"), []byte("fLaC")} {
		i := bytes.Index(init, tag)
		if i < 4 {
			continue
		}
		boxSize := int(binary.BigEndian.Uint32(init[i-4 : i]))
		// AudioSampleEntry header: 8-byte box header + 6 reserved + 2 data_ref_idx + 8 reserved + 2 channelcount = 26 bytes minimum.
		if boxSize < 28 || i-4+boxSize > len(init) || i+22 > len(init) {
			continue
		}
		ch := int(binary.BigEndian.Uint16(init[i+20 : i+22]))
		if ch >= 1 && ch <= 16 {
			return formatChannelCount(ch)
		}
	}
	return ""
}

func formatChannelCount(ch int) string {
	if ch <= 0 || ch > 32 {
		return ""
	}
	if ch < 10 {
		return string(rune('0' + ch))
	}
	return string([]byte{byte('0' + ch/10), byte('0' + ch%10)})
}
