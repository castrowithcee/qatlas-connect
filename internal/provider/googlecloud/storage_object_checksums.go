package googlecloud

import (
	"encoding/base64"
	"strconv"

	"github.com/castrowithcee/qatlas-connect/internal/capability"
)

// objectChecksumArguments are the checksums of the content of objects.insert. They go into the metadata part of
// the multipart upload, where Cloud Storage compares them with the received bytes and stores nothing on a
// mismatch. Qatlas computes no checksum of its own.
type objectChecksumArguments struct {
	CRC32C  string `json:"crc32c"`
	MD5Hash string `json:"md5_hash"`
}

const objectChecksumProps = `"crc32c":{"type":"string","minLength":8,"maxLength":8},` +
	`"md5_hash":{"type":"string","minLength":24,"maxLength":24}`

var (
	writeCRC32CArgument = capability.Argument{Name: "crc32c", Description: "CRC32C of the content after decoding, " +
		"as base64 of its 4 bytes in big-endian order; Google refuses the upload if the content does not match"}
	writeMD5Argument = capability.Argument{Name: "md5_hash", Description: "MD5 of the content after decoding, as " +
		"base64 of its 16 bytes; Google refuses the upload if the content does not match"}
)

func (c objectChecksumArguments) check() error {
	if err := checkDigest("crc32c", c.CRC32C, 4); err != nil {
		return err
	}
	return checkDigest("md5_hash", c.MD5Hash, 16)
}

// checkDigest refuses a value that is not the padded standard base64 of exactly size bytes.
func checkDigest(argument, value string, size int) error {
	if value == "" {
		return nil
	}
	data, err := base64.StdEncoding.Strict().DecodeString(value)
	if err != nil || len(data) != size || len(value) != base64.StdEncoding.EncodedLen(size) {
		return badRequest(argument + " must be the base64 form of " + strconv.Itoa(size) + " bytes")
	}
	return nil
}

func (c objectChecksumArguments) apply(object map[string]any) {
	if c.CRC32C != "" {
		object["crc32c"] = c.CRC32C
	}
	if c.MD5Hash != "" {
		object["md5Hash"] = c.MD5Hash
	}
}
