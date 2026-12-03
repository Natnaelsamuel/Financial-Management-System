package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"
)

const (
	accessTTL      = 15 * time.Minute
	refreshTTL     = 30 * 24 * time.Hour
	issuer         = "financial-management"
	passwordPrefix = "$argon2id$v=19$m=65536,t=2,p=1$"
)

func validPassword(password string) bool {
	length := utf8.RuneCountInString(password)
	return length >= 10 && length <= 128
}

func hashPassword(password string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	hash := argon2.IDKey([]byte(password), salt, 2, 64*1024, 1, 32)
	return passwordPrefix + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(hash)
}

func passwordMatches(encoded, password string) bool {
	value, ok := strings.CutPrefix(encoded, passwordPrefix)
	if !ok {
		return false
	}
	saltText, hashText, ok := strings.Cut(value, "$")
	if !ok {
		return false
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(saltText)
	hash, hashErr := base64.RawStdEncoding.DecodeString(hashText)
	if saltErr != nil || hashErr != nil || len(salt) != 16 || len(hash) != 32 {
		return false
	}
	return subtle.ConstantTimeCompare(argon2.IDKey([]byte(password), salt, 2, 64*1024, 1, 32), hash) == 1
}

func newToken() string {
	var bytes [32]byte
	_, _ = rand.Read(bytes[:])
	return base64.RawURLEncoding.EncodeToString(bytes[:])
}

func tokenHash(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

type accessClaims struct {
	UserID    uuid.UUID `json:"user_id"`
	CompanyID string    `json:"company_id"`
	Role      string    `json:"role"`
	jwt.RegisteredClaims
}

func (s *Service) signAccessToken(identity Identity, now time.Time) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims{
		UserID: identity.UserID, CompanyID: identity.TxOptions().CompanyID, Role: identity.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: issuer, ID: uuid.NewString(), IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(accessTTL)),
		},
	}).SignedString(s.key)
}

func (s *Service) readIdentity(raw string) (Identity, error) {
	var claims accessClaims
	token, err := jwt.ParseWithClaims(raw, &claims, func(_ *jwt.Token) (any, error) {
		return s.key, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(), jwt.WithTimeFunc(s.now))
	if err != nil || !token.Valid || claims.UserID == uuid.Nil {
		return Identity{}, ErrUnauthorized
	}
	identity := Identity{UserID: claims.UserID, Role: claims.Role}
	if claims.CompanyID != "" {
		id, err := uuid.Parse(claims.CompanyID)
		if err != nil || id == uuid.Nil || (claims.Role != "admin" && claims.Role != "finance") {
			return Identity{}, ErrUnauthorized
		}
		identity.CompanyID = id
	} else if claims.Role != "" {
		return Identity{}, ErrUnauthorized
	}
	return identity, nil
}
