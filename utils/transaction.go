package utils

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
	_ "time/tzdata"
)

const istLocationName = "Asia/Kolkata"

// GenerateTransactionID generates a cryptographically random unique transaction ID
// in the format TXN-<hex>.
func GenerateTransactionID() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate transaction ID: %w", err)
	}
	return "TXN-" + hex.EncodeToString(buf), nil
}

// LoadISTLocation loads the Indian Standard Time (Asia/Kolkata) timezone location.
func LoadISTLocation() (*time.Location, error) {
	loc, err := time.LoadLocation(istLocationName)
	if err != nil {
		return nil, fmt.Errorf("load %s timezone: %w", istLocationName, err)
	}
	return loc, nil
}

// NowIST returns the current timestamp in the Asia/Kolkata timezone.
func NowIST() (time.Time, error) {
	loc, err := LoadISTLocation()
	if err != nil {
		return time.Time{}, err
	}
	return time.Now().In(loc), nil
}
