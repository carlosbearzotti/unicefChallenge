package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims define o payload do JWT de sessão do usuário.
type Claims struct {
	UserID  string `json:"uid"`
	Address string `json:"address"`
	Role    string `json:"role"`
	Nonce   string `json:"nonce"`
	jwt.RegisteredClaims
}

// Service emite e valida JWTs.
type Service struct {
	secret []byte
	ttl    time.Duration
}

// NewService cria um serviço de JWT.
func NewService(secret string, ttl time.Duration) *Service {
	return &Service{secret: []byte(secret), ttl: ttl}
}

// Issue gera um token para um usuário com papel.
func (s *Service) Issue(userID, address, role, nonce string) (string, error) {
	claims := Claims{
		UserID:  userID,
		Address: address,
		Role:    role,
		Nonce:   nonce,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(s.ttl)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
}

// Parse valida o token e devolve os claims.
func (s *Service) Parse(token string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(token, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("metodo de assinatura inesperado")
		}
		return s.secret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := parsed.Claims.(*Claims)
	if !ok || !parsed.Valid {
		return nil, errors.New("claims invalidos")
	}
	return claims, nil
}
