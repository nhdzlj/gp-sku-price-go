package fdfe

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand"
	"strings"
)

const (
	WireVarint  = 0
	WireFixed64 = 1
	WireLen     = 2
	WireFixed32 = 5
)

type wireField struct {
	wireType int
	varint   uint64
	data     []byte
}

func encodeVarint(v uint64) []byte {
	out := make([]byte, 0, 10)
	for {
		b := byte(v & 0x7F)
		v >>= 7
		if v != 0 {
			out = append(out, b|0x80)
		} else {
			out = append(out, b)
			break
		}
	}
	return out
}

func encodeTag(fieldNum int, wireType int) []byte {
	return encodeVarint(uint64((fieldNum << 3) | wireType))
}

func encodeBytes(fieldNum int, data []byte) []byte {
	var out []byte
	out = append(out, encodeTag(fieldNum, WireLen)...)
	out = append(out, encodeVarint(uint64(len(data)))...)
	out = append(out, data...)
	return out
}

func encodeStr(fieldNum int, s string) []byte {
	return encodeBytes(fieldNum, []byte(s))
}

func encodeInt(fieldNum int, v int64) []byte {
	var out []byte
	out = append(out, encodeTag(fieldNum, WireVarint)...)
	out = append(out, encodeVarint(uint64(v))...)
	return out
}

func decodeVarint(buf []byte, offset int) (uint64, int, error) {
	var result uint64
	var shift uint
	for offset < len(buf) {
		b := buf[offset]
		offset++
		result |= uint64(b&0x7F) << shift
		if b&0x80 == 0 {
			return result, offset, nil
		}
		shift += 7
		if shift > 70 {
			return 0, offset, errors.New("malformed varint")
		}
	}
	return 0, offset, errors.New("unexpected EOF while decoding varint")
}

func parseFields(buf []byte) (map[int][]wireField, error) {
	fields := make(map[int][]wireField)
	offset := 0
	n := len(buf)
	for offset < n {
		tag, next, err := decodeVarint(buf, offset)
		if err != nil {
			return nil, err
		}
		offset = next
		fieldNum := int(tag >> 3)
		wireType := int(tag & 0x07)

		switch wireType {
		case WireVarint:
			val, nextOff, err := decodeVarint(buf, offset)
			if err != nil {
				return nil, err
			}
			offset = nextOff
			fields[fieldNum] = append(fields[fieldNum], wireField{wireType: WireVarint, varint: val})
		case WireFixed64:
			if offset+8 > n {
				return nil, errors.New("unexpected EOF in fixed64")
			}
			fields[fieldNum] = append(fields[fieldNum], wireField{wireType: WireFixed64, data: buf[offset : offset+8]})
			offset += 8
		case WireLen:
			sizeU, nextOff, err := decodeVarint(buf, offset)
			if err != nil {
				return nil, err
			}
			offset = nextOff
			size := int(sizeU)
			if size < 0 || offset+size > n {
				return nil, errors.New("unexpected EOF in length-delimited field")
			}
			fields[fieldNum] = append(fields[fieldNum], wireField{wireType: WireLen, data: buf[offset : offset+size]})
			offset += size
		case WireFixed32:
			if offset+4 > n {
				return nil, errors.New("unexpected EOF in fixed32")
			}
			fields[fieldNum] = append(fields[fieldNum], wireField{wireType: WireFixed32, data: buf[offset : offset+4]})
			offset += 4
		default:
			return nil, fmt.Errorf("unsupported wire type %d at offset %d", wireType, offset)
		}
	}
	return fields, nil
}

// EncodeSkuDetailsRequest encodes FDFE SkuDetailsRequest protobuf payload matching microg/GmsCore.
func EncodeSkuDetailsRequest(packageName string, skuIDs []string, productType string) []byte {
	var out []byte
	out = append(out, encodeInt(1, 18)...) // apiVersion = 18
	out = append(out, encodeStr(2, packageName)...)
	out = append(out, encodeStr(3, strings.ToLower(productType))...)
	for _, sku := range skuIDs {
		out = append(out, encodeStr(4, sku)...)
	}
	out = append(out, encodeInt(6, 1)...) // isWifi = true
	extra := encodeStr(1, "6.2.1")        // sdkVersion
	out = append(out, encodeBytes(7, extra)...)
	return out
}

type DecodedSkuDetailsResponse struct {
	SkuJSONList         []string
	FailedStatusCode    *int
	FailedMessage       string
	DisplayErrorMessage string
}

// DecodeGoogleApiSkuResponse decodes GoogleApiResponse -> payload.skuDetailsResponse.
func DecodeGoogleApiSkuResponse(raw []byte) (*DecodedSkuDetailsResponse, error) {
	root, err := parseFields(raw)
	if err != nil {
		return nil, err
	}
	res := &DecodedSkuDetailsResponse{}

	// Field 2: ServerCommands -> displayErrorMessage (field 2)
	for _, cmd := range root[2] {
		if cmd.wireType != WireLen {
			continue
		}
		cmdFields, err := parseFields(cmd.data)
		if err != nil {
			continue
		}
		for _, msg := range cmdFields[2] {
			if msg.wireType == WireLen {
				res.DisplayErrorMessage = string(msg.data)
			}
		}
	}

	// Field 1: Payload -> Field 82: SkuDetailsResponse
	for _, payload := range root[1] {
		if payload.wireType != WireLen {
			continue
		}
		payloadFields, err := parseFields(payload.data)
		if err != nil {
			continue
		}
		for _, skuResp := range payloadFields[82] {
			if skuResp.wireType != WireLen {
				continue
			}
			respFields, err := parseFields(skuResp.data)
			if err != nil {
				continue
			}
			// Field 1: repeated SkuDetails (field 1 = skuDetails JSON string)
			for _, detail := range respFields[1] {
				if detail.wireType != WireLen {
					continue
				}
				detailFields, err := parseFields(detail.data)
				if err != nil {
					continue
				}
				for _, js := range detailFields[1] {
					if js.wireType == WireLen {
						text := strings.TrimSpace(string(js.data))
						if text != "" {
							res.SkuJSONList = append(res.SkuJSONList, text)
						}
					}
				}
			}
			// Field 4: FailedResponse (field 1 = statusCode, field 2 = msg)
			for _, fail := range respFields[4] {
				if fail.wireType != WireLen {
					continue
				}
				failFields, err := parseFields(fail.data)
				if err != nil {
					continue
				}
				for _, code := range failFields[1] {
					if code.wireType == WireVarint {
						v := int(code.varint)
						res.FailedStatusCode = &v
					}
				}
				for _, msg := range failFields[2] {
					if msg.wireType == WireLen {
						res.FailedMessage = string(msg.data)
					}
				}
			}
		}
	}
	return res, nil
}

// EncodeCheckinRequest encodes minimal Android CheckinRequest for first-time GSF ID generation.
func EncodeCheckinRequest(locale, timeZone string) []byte {
	if locale == "" {
		locale = "en_US"
	}
	if timeZone == "" {
		timeZone = "America/New_York"
	}
	var build []byte
	build = append(build, encodeStr(1, "google/husky/husky:14/AP2A.240905.003/12231197:user/release-keys")...)
	build = append(build, encodeStr(2, "husky")...)
	build = append(build, encodeStr(3, "google")...)
	build = append(build, encodeStr(6, "android-google")...)
	build = append(build, encodeInt(7, 1725500000)...)
	build = append(build, encodeStr(9, "husky")...)
	build = append(build, encodeInt(10, 34)...)
	build = append(build, encodeStr(11, "Pixel 8 Pro")...)
	build = append(build, encodeStr(12, "Google")...)
	build = append(build, encodeStr(13, "husky")...)

	var checkin []byte
	checkin = append(checkin, encodeBytes(1, build)...)
	checkin = append(checkin, encodeInt(2, 0)...)
	checkin = append(checkin, encodeStr(8, "WIFI::")...)
	checkin = append(checkin, encodeInt(9, 0)...)

	var req []byte
	req = append(req, encodeInt(2, 0)...)
	req = append(req, encodeBytes(4, checkin)...)
	req = append(req, encodeStr(6, locale)...)
	req = append(req, encodeInt(7, rand.Int63())...)
	req = append(req, encodeStr(12, timeZone)...)
	req = append(req, encodeInt(14, 3)...)
	req = append(req, encodeInt(20, 0)...)
	return req
}

type CheckinResult struct {
	AndroidID        uint64
	GsfIDHex         string
	SecurityToken    uint64
	ConsistencyToken string
}

// DecodeCheckinResponse decodes Android CheckinResponse.
func DecodeCheckinResponse(raw []byte) (*CheckinResult, error) {
	fields, err := parseFields(raw)
	if err != nil {
		return nil, err
	}
	var androidID uint64
	var securityToken uint64
	var consistencyToken string

	for _, f := range fields[7] {
		if f.wireType == WireFixed64 && len(f.data) == 8 {
			androidID = binary.LittleEndian.Uint64(f.data)
		}
	}
	for _, f := range fields[8] {
		if f.wireType == WireFixed64 && len(f.data) == 8 {
			securityToken = binary.LittleEndian.Uint64(f.data)
		}
	}
	for _, f := range fields[12] {
		if f.wireType == WireLen {
			consistencyToken = string(f.data)
		}
	}
	if androidID == 0 {
		return nil, errors.New("CheckinResponse did not contain androidId")
	}
	return &CheckinResult{
		AndroidID:        androidID,
		GsfIDHex:         fmt.Sprintf("%x", androidID),
		SecurityToken:    securityToken,
		ConsistencyToken: consistencyToken,
	}, nil
}
