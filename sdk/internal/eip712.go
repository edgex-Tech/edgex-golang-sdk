package internal

import (
	"encoding/hex"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	gethmath "github.com/ethereum/go-ethereum/common/math"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
)

// TypedData aliases go-ethereum EIP-712 typed data structure.
type TypedData = apitypes.TypedData

// TypedDataType aliases go-ethereum EIP-712 type structure.
type TypedDataType = apitypes.Type

// TypedDataTypes aliases go-ethereum EIP-712 type dictionary.
type TypedDataTypes = apitypes.Types

// TypedDataDomain aliases go-ethereum EIP-712 domain structure.
type TypedDataDomain = apitypes.TypedDataDomain

// TypedDataMessage aliases go-ethereum EIP-712 message structure.
type TypedDataMessage = apitypes.TypedDataMessage

// NewTypedDataDomain builds an EIP-712 domain from basic inputs.
func NewTypedDataDomain(name, version, chainID, verifyingContract string) (TypedDataDomain, error) {
	domain := TypedDataDomain{
		Name:    strings.TrimSpace(name),
		Version: strings.TrimSpace(version),
	}

	chainID = strings.TrimSpace(chainID)
	if chainID != "" {
		chainIDInt := big.NewInt(0)
		base := 10
		if strings.HasPrefix(strings.ToLower(chainID), "0x") {
			base = 0
		}
		if _, ok := chainIDInt.SetString(chainID, base); !ok {
			return TypedDataDomain{}, fmt.Errorf("invalid chain id: %s", chainID)
		}
		if chainIDInt.Sign() < 0 {
			return TypedDataDomain{}, fmt.Errorf("chain id must be non-negative: %s", chainID)
		}
		domain.ChainId = new(gethmath.HexOrDecimal256)
		if chainIDInt.BitLen() > 256 {
			return TypedDataDomain{}, fmt.Errorf("chain id too large")
		}
		(*big.Int)(domain.ChainId).Set(chainIDInt)
	}

	verifyingContract = strings.TrimSpace(verifyingContract)
	if verifyingContract != "" {
		if !common.IsHexAddress(verifyingContract) {
			return TypedDataDomain{}, fmt.Errorf("invalid verifying contract address: %s", verifyingContract)
		}
		domain.VerifyingContract = common.HexToAddress(verifyingContract).Hex()
	}

	return domain, nil
}

// DeriveAddressFromPrivateKey derives EVM address from a secp256k1 private key.
func DeriveAddressFromPrivateKey(privateKeyHex string) (string, error) {
	privateKeyHex = strings.TrimSpace(strings.TrimPrefix(privateKeyHex, "0x"))
	if privateKeyHex == "" {
		return "", fmt.Errorf("private key is empty")
	}

	privateKey, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		return "", fmt.Errorf("invalid private key: %w", err)
	}

	return crypto.PubkeyToAddress(privateKey.PublicKey).Hex(), nil
}

// SignTypedDataWithPrivateKey signs EIP-712 typed data and returns a 0x-prefixed signature.
func SignTypedDataWithPrivateKey(privateKeyHex string, typedData TypedData) (string, error) {
	privateKeyHex = strings.TrimSpace(strings.TrimPrefix(privateKeyHex, "0x"))
	if privateKeyHex == "" {
		return "", fmt.Errorf("private key is empty")
	}

	privateKey, err := crypto.HexToECDSA(privateKeyHex)
	if err != nil {
		return "", fmt.Errorf("invalid private key: %w", err)
	}

	digest, _, err := apitypes.TypedDataAndHash(typedData)
	if err != nil {
		return "", fmt.Errorf("failed to hash typed data: %w", err)
	}

	signature, err := crypto.Sign(digest, privateKey)
	if err != nil {
		return "", fmt.Errorf("failed to sign typed data: %w", err)
	}
	// Ethereum personal signatures generally encode v as 27/28.
	signature[64] += 27

	return "0x" + hex.EncodeToString(signature), nil
}

// HashTypedData computes the EIP-712 digest as a 0x-prefixed hex string.
func HashTypedData(typedData TypedData) (string, error) {
	digest, _, err := apitypes.TypedDataAndHash(typedData)
	if err != nil {
		return "", fmt.Errorf("failed to hash typed data: %w", err)
	}
	return "0x" + hex.EncodeToString(digest), nil
}

// RecoverTypedDataSigner recovers the 0x-prefixed EVM address and EIP-712 digest for a 65-byte signature.
func RecoverTypedDataSigner(typedData TypedData, signatureHex string) (string, string, error) {
	digest, _, err := apitypes.TypedDataAndHash(typedData)
	if err != nil {
		return "", "", fmt.Errorf("failed to hash typed data: %w", err)
	}
	cleaned := strings.TrimSpace(signatureHex)
	cleaned = strings.TrimPrefix(strings.TrimPrefix(cleaned, "0x"), "0X")
	sigBytes, err := hex.DecodeString(cleaned)
	if err != nil || len(sigBytes) != 65 {
		return "", "", fmt.Errorf("signature must be 65 bytes")
	}
	recSig := make([]byte, 65)
	copy(recSig, sigBytes)
	if recSig[64] >= 27 {
		recSig[64] -= 27
	}
	if recSig[64] > 1 {
		return "", "", fmt.Errorf("invalid signature recovery id: %d", sigBytes[64])
	}
	pubKey, err := crypto.SigToPub(digest, recSig)
	if err != nil {
		return "", "", fmt.Errorf("failed to recover public key: %w", err)
	}
	return crypto.PubkeyToAddress(*pubKey).Hex(), "0x" + hex.EncodeToString(digest), nil
}

// JoinL2SignatureHex packs r, s, v signature fields into a 0x-prefixed 65-byte hex string.
func JoinL2SignatureHex(r, s, v string) (string, error) {
	padWord := func(raw string) (string, error) {
		digits := strings.TrimSpace(raw)
		digits = strings.TrimPrefix(strings.TrimPrefix(digits, "0x"), "0X")
		if len(digits) == 0 || len(digits) > 64 {
			return "", fmt.Errorf("invalid 32-byte word")
		}
		if len(digits)%2 == 1 {
			digits = "0" + digits
		}
		if _, err := hex.DecodeString(digits); err != nil {
			return "", err
		}
		return strings.Repeat("0", 64-len(digits)) + strings.ToLower(digits), nil
	}
	rWord, err := padWord(r)
	if err != nil {
		return "", fmt.Errorf("invalid signature r: %w", err)
	}
	sWord, err := padWord(s)
	if err != nil {
		return "", fmt.Errorf("invalid signature s: %w", err)
	}
	vTrim := strings.TrimSpace(v)
	if vTrim == "" {
		return "", fmt.Errorf("empty signature v")
	}
	var vNum uint64
	if strings.HasPrefix(strings.ToLower(vTrim), "0x") {
		vNum, err = strconv.ParseUint(vTrim[2:], 16, 8)
	} else {
		vNum, err = strconv.ParseUint(vTrim, 10, 8)
	}
	if err != nil {
		return "", fmt.Errorf("invalid signature v: %w", err)
	}
	if vNum < 27 {
		vNum += 27
	}
	if vNum != 27 && vNum != 28 {
		return "", fmt.Errorf("unsupported signature v: %d", vNum)
	}
	return fmt.Sprintf("0x%s%s%02x", rWord, sWord, vNum), nil
}

// Keccak256Hex computes the Keccak-256 hash of data as a 0x-prefixed 32-byte hex string.
func Keccak256Hex(data []byte) string {
	return crypto.Keccak256Hash(data).Hex()
}

// NormalizeBytes32Hex validates a 32-byte hex string and returns it lowercase with a 0x prefix.
func NormalizeBytes32Hex(hexValue string) (string, error) {
	cleaned := strings.TrimSpace(hexValue)
	cleaned = strings.TrimPrefix(strings.TrimPrefix(cleaned, "0x"), "0X")
	if len(cleaned) != 64 {
		return "", fmt.Errorf("bytes32 value must be 64 hex characters")
	}
	raw, err := hex.DecodeString(cleaned)
	if err != nil {
		return "", fmt.Errorf("invalid bytes32 hex value: %w", err)
	}
	return "0x" + hex.EncodeToString(raw), nil
}
