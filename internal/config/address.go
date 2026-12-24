package config

import (
	"strings"

	"github.com/btcsuite/btcd/btcutil/base58"
	"github.com/btcsuite/btcd/btcutil/bech32"
)

func validAddress(address string) bool {
	if len(address) < 14 || len(address) > 90 {
		return false
	}
	if !strings.HasPrefix(strings.ToLower(address), "bc1") {
		if address[0] != '1' && address[0] != '3' || len(address) > 35 {
			return false
		}
		payload, version, err := base58.CheckDecode(address)
		return err == nil && len(payload) == 20 && (version == 0 || version == 5)
	}
	hrp, data, encoding, err := bech32.DecodeGeneric(address)
	if err != nil || hrp != "bc" || len(data) < 1 || data[0] > 16 {
		return false
	}
	program, err := bech32.ConvertBits(data[1:], 5, 8, false)
	if err != nil || len(program) < 2 || len(program) > 40 {
		return false
	}
	if data[0] == 0 {
		return encoding == bech32.Version0 && (len(program) == 20 || len(program) == 32)
	}
	return encoding == bech32.VersionM
}
