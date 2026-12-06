package mobi

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"html"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

const (
	noOffset uint32 = 0xffffffff

	encodingCP1252 = 1252
	encodingUTF8   = 65001

	exthFlagMask = 0x40
)

type PalmDOCHeader struct {
	Compression    uint16
	NumTextRecords uint16
	RecordSize     uint16
	Encryption     uint16
}

type MobiHeader struct {
	Magic          string
	Length         uint32
	Type           uint32
	Encoding       uint32
	UID            uint32
	Version        uint32
	TitleOffset    uint32
	TitleLength    uint32
	LocaleRegion   uint8
	LocaleLanguage uint8
	ResourceStart  uint32
	HuffCDIC       uint32
	NumHuffCDIC    uint32
	EXTHFlag       uint32
	TrailingFlags  uint32
	INDX           uint32
	Title          []byte
	Language       string
}

type KF8Header struct {
	ResourceStart uint32
	FDST          uint32
	NumFDST       uint32
	Frag          uint32
	Skel          uint32
	Guide         uint32
}

type EXTHData struct {
	Creators                 []string
	Publisher                string
	Description              string
	ISBN                     string
	Subjects                 []string
	Date                     string
	Contributors             []string
	Rights                   string
	SubjectCodes             []string
	Sources                  []string
	ASIN                     string
	Boundary                 uint32
	FixedLayout              string
	NumResources             uint32
	OriginalResolution       string
	ZeroGutter               string
	ZeroMargin               string
	CoverURI                 string
	RegionMagnification      string
	CoverOffset              uint32
	ThumbnailOffset          uint32
	Title                    string
	Languages                []string
	PageProgressionDirection string
}

type Headers struct {
	PalmDOC PalmDOCHeader
	Mobi    MobiHeader
	KF8     *KF8Header
	EXTH    *EXTHData
}

type Metadata struct {
	Title        string
	Author       string
	Authors      []string
	Description  string
	Language     string
	Identifier   string
	Publisher    string
	Published    string
	Subject      string
	Subjects     []string
	ISBN         string
	ASIN         string
	Rights       string
	Contributors []string
}

type CoverImage struct {
	Data      []byte
	MediaType string
}

type UploadContents struct {
	Metadata Metadata
	Cover    *CoverImage
}

type Container struct {
	PDB           PDBHeader
	Headers       Headers
	Record0       Headers
	StartRecord   uint32
	ResourceStart uint32
	IsKF8         bool
	Encryption    uint16

	data    []byte
	records []recordRange
}

var mobiLang = map[uint8][]string{
	1:  {"ar", "ar-SA", "ar-IQ", "ar-EG", "ar-LY", "ar-DZ", "ar-MA", "ar-TN", "ar-OM", "ar-YE", "ar-SY", "ar-JO", "ar-LB", "ar-KW", "ar-AE", "ar-BH", "ar-QA"},
	2:  {"bg"},
	3:  {"ca"},
	4:  {"zh", "zh-TW", "zh-CN", "zh-HK", "zh-SG"},
	5:  {"cs"},
	6:  {"da"},
	7:  {"de", "de-DE", "de-CH", "de-AT", "de-LU", "de-LI"},
	8:  {"el"},
	9:  {"en", "en-US", "en-GB", "en-AU", "en-CA", "en-NZ", "en-IE", "en-ZA", "en-JM", "", "en-BZ", "en-TT", "en-ZW", "en-PH"},
	10: {"es", "es-ES", "es-MX", "", "es-GT", "es-CR", "es-PA", "es-DO", "es-VE", "es-CO", "es-PE", "es-AR", "es-EC", "es-CL", "es-UY", "es-PY", "es-BO", "es-SV", "es-HN", "es-NI", "es-PR"},
	11: {"fi"},
	12: {"fr", "fr-FR", "fr-BE", "fr-CA", "fr-CH", "fr-LU", "fr-MC"},
	13: {"he"},
	14: {"hu"},
	15: {"is"},
	16: {"it", "it-IT", "it-CH"},
	17: {"ja"},
	18: {"ko"},
	19: {"nl", "nl-NL", "nl-BE"},
	20: {"no", "nb", "nn"},
	21: {"pl"},
	22: {"pt", "pt-BR", "pt-PT"},
	23: {"rm"},
	24: {"ro"},
	25: {"ru"},
	26: {"hr", "", "sr"},
	27: {"sk"},
	28: {"sq"},
	29: {"sv", "sv-SE", "sv-FI"},
	30: {"th"},
	31: {"tr"},
	32: {"ur"},
	33: {"id"},
	34: {"uk"},
	35: {"be"},
	36: {"sl"},
	37: {"et"},
	38: {"lv"},
	39: {"lt"},
	41: {"fa"},
	42: {"vi"},
	43: {"hy"},
	44: {"az"},
	45: {"eu"},
	46: {"hsb"},
	47: {"mk"},
	48: {"st"},
	49: {"ts"},
	50: {"tn"},
	52: {"xh"},
	53: {"zu"},
	54: {"af"},
	55: {"ka"},
	56: {"fo"},
	57: {"hi"},
	58: {"mt"},
	59: {"se"},
	62: {"ms"},
	63: {"kk"},
	65: {"sw"},
	67: {"uz", "", "uz-UZ"},
	68: {"tt"},
	69: {"bn"},
	70: {"pa"},
	71: {"gu"},
	72: {"or"},
	73: {"ta"},
	74: {"te"},
	75: {"kn"},
	76: {"ml"},
	77: {"as"},
	78: {"mr"},
	79: {"sa"},
	82: {"cy", "cy-GB"},
	83: {"gl", "gl-ES"},
	87: {"kok"},
	97: {"ne"},
	98: {"fy"},
}

func Open(input []byte) (*Container, error) {
	pdb, records, err := parsePDB(input)
	if err != nil {
		return nil, err
	}

	c := &Container{
		PDB:     pdb,
		data:    input,
		records: records,
	}

	rec0, err := c.LoadRecord(0)
	if err != nil {
		return nil, err
	}
	if pdb.Type+pdb.Creator == "TEXtREAd" {
		if len(rec0) >= 16 {
			palmdoc := parsePalmDOCHeader(rec0)
			if palmdoc.Encryption != 0 {
				hdrs := Headers{
					PalmDOC: palmdoc,
					Mobi: MobiHeader{
						ResourceStart: noOffset,
						HuffCDIC:      noOffset,
						INDX:          noOffset,
					},
				}
				c.Record0 = hdrs
				c.Headers = hdrs
				c.ResourceStart = noOffset
				c.Encryption = palmdoc.Encryption
				return c, nil
			}
		}
		return nil, newError(ErrUnsupportedFormat, "PalmDOC TEXtREAd files are not supported", nil)
	}
	record0Headers, err := parseHeaders(rec0)
	if err != nil {
		return nil, err
	}

	c.Record0 = record0Headers
	c.Headers = record0Headers
	// Combo KF8 files resolve shared resources relative to record 0's resourceStart.
	c.ResourceStart = record0Headers.Mobi.ResourceStart
	c.IsKF8 = record0Headers.Mobi.Version >= 8
	c.Encryption = record0Headers.PalmDOC.Encryption

	if !c.IsKF8 && record0Headers.EXTH != nil && record0Headers.EXTH.Boundary < noOffset {
		boundary := record0Headers.EXTH.Boundary
		boundaryRec, err := c.LoadRecord(boundary)
		if err == nil && bytes.Equal(boundaryRec, []byte("BOUNDARY")) {
			boundary++
			boundaryRec, err = c.LoadRecord(boundary)
		}
		if err == nil && boundary > 0 {
			if kf8Headers, err := parseHeaders(boundaryRec); err == nil && kf8Headers.KF8 != nil {
				c.Headers = kf8Headers
				c.StartRecord = boundary
				c.IsKF8 = true
				if c.Encryption == 0 && kf8Headers.PalmDOC.Encryption != 0 {
					c.Encryption = kf8Headers.PalmDOC.Encryption
				}
			}
		}
	}

	return c, nil
}

func Validate(input []byte) error {
	_, err := Open(input)
	return err
}

func ReadUpload(input []byte, fallbackTitle string, includeCover bool) (UploadContents, error) {
	c, err := Open(input)
	if err != nil {
		return UploadContents{}, err
	}

	fallbackTitle = strings.TrimSpace(fallbackTitle)
	if fallbackTitle == "" {
		fallbackTitle = "Untitled"
	}

	meta := c.Metadata()
	if meta.Title == "" {
		meta.Title = fallbackTitle
	}
	if meta.Author == "" {
		meta.Author = "Unknown Author"
	}

	out := UploadContents{Metadata: meta}
	if includeCover {
		cover, err := c.Cover()
		if err != nil {
			return UploadContents{}, err
		}
		out.Cover = cover
	}
	return out, nil
}

func (c *Container) RecordCount() int {
	return len(c.records)
}

func (c *Container) LoadRecord(index uint32) ([]byte, error) {
	if uint64(index) >= uint64(len(c.records)) {
		return nil, newError(ErrInvalidMobi, fmt.Sprintf("record index %d out of bounds (count %d)", index, len(c.records)), nil)
	}
	r := c.records[index]
	return c.data[r.Start:r.End], nil
}

func (c *Container) LoadResource(index uint32) ([]byte, error) {
	if c.ResourceStart == noOffset {
		return nil, newError(ErrInvalidMobi, "container has no resource section", nil)
	}
	target := uint64(c.ResourceStart) + uint64(index)
	if target >= uint64(len(c.records)) {
		return nil, newError(ErrInvalidMobi, fmt.Sprintf("resource index %d out of bounds", index), nil)
	}
	return c.LoadRecord(uint32(target))
}

func (c *Container) IsEncrypted() bool {
	return c.Encryption != 0
}

func (c *Container) RequireUnencrypted() error {
	if c.IsEncrypted() {
		return newError(ErrProtectedMobi, "MOBI/AZW3 file is DRM-protected", nil)
	}
	return nil
}

func (c *Container) Metadata() Metadata {
	mobi := c.Headers.Mobi
	exth := c.Headers.EXTH

	var out Metadata
	if mobi.UID != 0 {
		out.Identifier = strconv.FormatUint(uint64(mobi.UID), 10)
	}

	if exth != nil {
		out.Title = cleanText(exth.Title)
		out.Publisher = cleanText(exth.Publisher)
		out.Description = cleanText(exth.Description)
		out.Published = cleanText(exth.Date)
		out.ISBN = cleanText(exth.ISBN)
		out.ASIN = cleanText(exth.ASIN)
		out.Rights = cleanText(exth.Rights)

		for _, creator := range exth.Creators {
			if cleaned := cleanText(creator); cleaned != "" {
				out.Authors = append(out.Authors, cleaned)
			}
		}
		if len(out.Authors) > 0 {
			out.Author = out.Authors[0]
		}

		for _, contrib := range exth.Contributors {
			if cleaned := cleanText(contrib); cleaned != "" {
				out.Contributors = append(out.Contributors, cleaned)
			}
		}

		seenSubj := make(map[string]struct{})
		for _, subj := range exth.Subjects {
			cleaned := cleanText(subj)
			if cleaned == "" {
				continue
			}
			key := strings.ToLower(cleaned)
			if _, ok := seenSubj[key]; ok {
				continue
			}
			seenSubj[key] = struct{}{}
			out.Subjects = append(out.Subjects, cleaned)
		}
		if len(out.Subjects) > 0 {
			out.Subject = out.Subjects[0]
		}

		for _, lang := range exth.Languages {
			if cleaned := cleanText(lang); cleaned != "" {
				out.Language = cleaned
				break
			}
		}
	}

	if out.Title == "" && len(mobi.Title) > 0 {
		out.Title = cleanText(decodeText(mobi.Title, mobi.Encoding))
	}
	if out.Title == "" && c.PDB.Name != "" {
		out.Title = strings.TrimSpace(decodeText([]byte(c.PDB.Name), c.Record0.Mobi.Encoding))
	}
	if out.Language == "" {
		out.Language = mobi.Language
	}
	return out
}

func (c *Container) Cover() (*CoverImage, error) {
	if c.ResourceStart == noOffset {
		return nil, nil
	}

	var offsets []uint32
	addOffset := func(off uint32) {
		if off == noOffset {
			return
		}
		for _, existing := range offsets {
			if existing == off {
				return
			}
		}
		offsets = append(offsets, off)
	}

	if c.Headers.EXTH != nil {
		addOffset(c.Headers.EXTH.CoverOffset)
		addOffset(c.Headers.EXTH.ThumbnailOffset)
	}
	if c.Record0.EXTH != nil && c.Record0.EXTH != c.Headers.EXTH {
		addOffset(c.Record0.EXTH.CoverOffset)
		addOffset(c.Record0.EXTH.ThumbnailOffset)
	}

	for _, off := range offsets {
		raw, err := c.LoadResource(off)
		if err != nil || len(raw) == 0 {
			continue
		}
		if mediaType := sniffCoverMediaType(raw); mediaType != "" {
			cp := make([]byte, len(raw))
			copy(cp, raw)
			return &CoverImage{
				Data:      cp,
				MediaType: mediaType,
			}, nil
		}
	}

	return nil, nil
}

func parsePalmDOCHeader(buf []byte) PalmDOCHeader {
	return PalmDOCHeader{
		Compression:    binary.BigEndian.Uint16(buf[0:2]),
		NumTextRecords: binary.BigEndian.Uint16(buf[8:10]),
		RecordSize:     binary.BigEndian.Uint16(buf[10:12]),
		Encryption:     binary.BigEndian.Uint16(buf[12:14]),
	}
}

func parseHeaders(buf []byte) (Headers, error) {
	if len(buf) < 24 {
		return Headers{}, newError(ErrInvalidMobi, "MOBI header record is truncated", nil)
	}

	palmdoc := parsePalmDOCHeader(buf)

	magic := string(buf[16:20])
	if magic != "MOBI" {
		return Headers{}, newError(ErrInvalidMobi, fmt.Sprintf("missing MOBI header magic (got %q)", magic), nil)
	}

	mobiLen := binary.BigEndian.Uint32(buf[20:24])
	if mobiLen < 8 {
		return Headers{}, newError(ErrInvalidMobi, fmt.Sprintf("invalid MOBI header length %d", mobiLen), nil)
	}
	headerEnd64 := uint64(16) + uint64(mobiLen)
	if headerEnd64 > uint64(len(buf)) {
		return Headers{}, newError(ErrInvalidMobi, "MOBI header extends past end of record", nil)
	}
	headerEnd := int(headerEnd64)

	mobi := MobiHeader{
		Magic:         magic,
		Length:        mobiLen,
		ResourceStart: noOffset,
		HuffCDIC:      noOffset,
		INDX:          noOffset,
	}
	if headerEnd >= 28 {
		mobi.Type = binary.BigEndian.Uint32(buf[24:28])
	}
	if headerEnd >= 32 {
		mobi.Encoding = binary.BigEndian.Uint32(buf[28:32])
	}
	if headerEnd >= 36 {
		mobi.UID = binary.BigEndian.Uint32(buf[32:36])
	}
	if headerEnd >= 40 {
		mobi.Version = binary.BigEndian.Uint32(buf[36:40])
	}
	if headerEnd >= 92 {
		mobi.TitleOffset = binary.BigEndian.Uint32(buf[84:88])
		mobi.TitleLength = binary.BigEndian.Uint32(buf[88:92])
	}
	if headerEnd >= 96 {
		mobi.LocaleRegion = buf[94]
		mobi.LocaleLanguage = buf[95]
	}
	if headerEnd >= 112 {
		mobi.ResourceStart = binary.BigEndian.Uint32(buf[108:112])
	}
	if headerEnd >= 120 {
		mobi.HuffCDIC = binary.BigEndian.Uint32(buf[112:116])
		mobi.NumHuffCDIC = binary.BigEndian.Uint32(buf[116:120])
	}
	if headerEnd >= 132 {
		mobi.EXTHFlag = binary.BigEndian.Uint32(buf[128:132])
	}
	if headerEnd >= 244 {
		mobi.TrailingFlags = binary.BigEndian.Uint32(buf[240:244])
	}
	if headerEnd >= 248 {
		mobi.INDX = binary.BigEndian.Uint32(buf[244:248])
	}

	if mobi.TitleLength > 0 && uint64(mobi.TitleOffset)+uint64(mobi.TitleLength) <= uint64(len(buf)) {
		start := int(mobi.TitleOffset)
		end := start + int(mobi.TitleLength)
		mobi.Title = append([]byte(nil), buf[start:end]...)
	}
	mobi.Language = resolveMobiLanguage(mobi.LocaleLanguage, mobi.LocaleRegion)

	var exth *EXTHData
	if (mobi.EXTHFlag & exthFlagMask) != 0 {
		parsedEXTH, err := parseEXTH(buf[headerEnd:], mobi.Encoding)
		if err != nil {
			return Headers{}, err
		}
		exth = parsedEXTH
	}

	var kf8 *KF8Header
	if mobi.Version >= 8 {
		kf8 = &KF8Header{
			ResourceStart: mobi.ResourceStart,
			FDST:          noOffset,
			Frag:          noOffset,
			Skel:          noOffset,
			Guide:         noOffset,
		}
		if headerEnd >= 200 {
			kf8.FDST = binary.BigEndian.Uint32(buf[192:196])
			kf8.NumFDST = binary.BigEndian.Uint32(buf[196:200])
		}
		if headerEnd >= 252 {
			kf8.Frag = binary.BigEndian.Uint32(buf[248:252])
		}
		if headerEnd >= 256 {
			kf8.Skel = binary.BigEndian.Uint32(buf[252:256])
		}
		if headerEnd >= 264 {
			kf8.Guide = binary.BigEndian.Uint32(buf[260:264])
		}
	}

	return Headers{
		PalmDOC: palmdoc,
		Mobi:    mobi,
		KF8:     kf8,
		EXTH:    exth,
	}, nil
}

func walkEXTH(buf []byte, visit func(recordType uint32, record []byte)) (int, error) {
	if len(buf) < 12 {
		return 0, newError(ErrInvalidMobi, "EXTH header is truncated", nil)
	}
	if string(buf[0:4]) != "EXTH" {
		return 0, newError(ErrInvalidMobi, "invalid EXTH header magic", nil)
	}
	exthLen := binary.BigEndian.Uint32(buf[4:8])
	count := binary.BigEndian.Uint32(buf[8:12])
	if exthLen < 12 || uint64(exthLen) > uint64(len(buf)) {
		return 0, newError(ErrInvalidMobi, "invalid EXTH header length", nil)
	}
	limit := int(exthLen)
	offset := 12
	for i := uint32(0); i < count; i++ {
		if offset+8 > limit {
			return 0, newError(ErrInvalidMobi, "EXTH record header is truncated", nil)
		}
		recType := binary.BigEndian.Uint32(buf[offset : offset+4])
		recLen := binary.BigEndian.Uint32(buf[offset+4 : offset+8])
		if recLen < 8 || uint64(offset)+uint64(recLen) > uint64(limit) {
			return 0, newError(ErrInvalidMobi, fmt.Sprintf("invalid EXTH record length %d for type %d", recLen, recType), nil)
		}
		end := offset + int(recLen)
		visit(recType, buf[offset:end])
		offset = end
	}
	if !isZeroPadding(buf[offset:limit]) {
		return 0, newError(ErrInvalidMobi, "invalid EXTH padding", nil)
	}
	return limit, nil
}

func isZeroPadding(data []byte) bool {
	return len(bytes.Trim(data, "\x00")) == 0
}

func parseEXTH(buf []byte, encoding uint32) (*EXTHData, error) {
	out := &EXTHData{
		Boundary:        noOffset,
		CoverOffset:     noOffset,
		ThumbnailOffset: noOffset,
	}

	_, err := walkEXTH(buf, func(recType uint32, record []byte) {
		data := record[8:]
		switch recType {
		case exthAuthor:
			out.Creators = append(out.Creators, decodeText(data, encoding))
		case exthPublisher:
			out.Publisher = decodeText(data, encoding)
		case exthDescription:
			out.Description = decodeText(data, encoding)
		case exthISBN:
			out.ISBN = decodeText(data, encoding)
		case exthSubject:
			out.Subjects = append(out.Subjects, decodeText(data, encoding))
		case exthPublished:
			out.Date = decodeText(data, encoding)
		case 108:
			out.Contributors = append(out.Contributors, decodeText(data, encoding))
		case 109:
			out.Rights = decodeText(data, encoding)
		case 110:
			out.SubjectCodes = append(out.SubjectCodes, decodeText(data, encoding))
		case 112:
			out.Sources = append(out.Sources, decodeText(data, encoding))
		case 113:
			out.ASIN = decodeText(data, encoding)
		case exthBoundary:
			if v, ok := decodeUint(data); ok {
				out.Boundary = v
			}
		case 122:
			out.FixedLayout = decodeText(data, encoding)
		case 125:
			if v, ok := decodeUint(data); ok {
				out.NumResources = v
			}
		case 126:
			out.OriginalResolution = decodeText(data, encoding)
		case 127:
			out.ZeroGutter = decodeText(data, encoding)
		case 128:
			out.ZeroMargin = decodeText(data, encoding)
		case 129:
			out.CoverURI = decodeText(data, encoding)
		case 132:
			out.RegionMagnification = decodeText(data, encoding)
		case 201:
			if v, ok := decodeUint(data); ok {
				out.CoverOffset = v
			}
		case 202:
			if v, ok := decodeUint(data); ok {
				out.ThumbnailOffset = v
			}
		case exthTitle:
			out.Title = decodeText(data, encoding)
		case exthLanguage:
			out.Languages = append(out.Languages, decodeText(data, encoding))
		case 527:
			out.PageProgressionDirection = decodeText(data, encoding)
		}
	})
	return out, err
}

func decodeUint(data []byte) (uint32, bool) {
	switch len(data) {
	case 4:
		return binary.BigEndian.Uint32(data), true
	case 2:
		return uint32(binary.BigEndian.Uint16(data)), true
	case 1:
		return uint32(data[0]), true
	default:
		return 0, false
	}
}

func decodeText(data []byte, encoding uint32) string {
	trimmed := bytes.TrimRight(data, "\x00")
	if len(trimmed) == 0 {
		return ""
	}
	if encoding == encodingCP1252 {
		if decoded, err := charmap.Windows1252.NewDecoder().Bytes(trimmed); err == nil {
			return string(decoded)
		}
	}
	return string(trimmed)
}

func cleanText(s string) string {
	return strings.TrimSpace(html.UnescapeString(s))
}

func resolveMobiLanguage(langCode, regionCode uint8) string {
	variants, ok := mobiLang[langCode]
	if !ok || len(variants) == 0 {
		return ""
	}
	idx := int(regionCode >> 2)
	if idx < len(variants) && variants[idx] != "" {
		return variants[idx]
	}
	return variants[0]
}

func sniffCoverMediaType(data []byte) string {
	switch {
	case len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff:
		return "image/jpeg"
	case len(data) >= 8 && bytes.Equal(data[0:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return "image/png"
	case len(data) >= 6 && (bytes.Equal(data[0:6], []byte("GIF87a")) || bytes.Equal(data[0:6], []byte("GIF89a"))):
		return "image/gif"
	case len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "image/webp"
	default:
		return ""
	}
}
