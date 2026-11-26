package security

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type JWTManager struct {
	key        []byte
	expiration time.Duration
}

type Claims struct {
	UID int64 `json:"uid"`
	jwt.RegisteredClaims
}

func NewJWTManager(secret string, expirationMs int64) *JWTManager {
	raw := []byte(secret)
	if len(raw) < 32 {
		padded := make([]byte, 32)
		copy(padded, raw)
		raw = padded
	}
	return &JWTManager{
		key:        raw,
		expiration: time.Duration(expirationMs) * time.Millisecond,
	}
}

func (j *JWTManager) GenerateToken(userID int64, username string) (string, error) {
	now := time.Now()
	claims := Claims{
		UID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   username,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(j.expiration)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString(j.key)
}

func (j *JWTManager) ParseToken(tokenStr string) (*Claims, error) {
	tok, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return j.key, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := tok.Claims.(*Claims)
	if !ok || !tok.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}
