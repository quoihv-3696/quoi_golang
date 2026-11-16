package dto

import "time"

// AccessTokenResponse là access token (Bearer) vừa cấp. expires_in là số giây hiệu lực kể từ lúc cấp.
type AccessTokenResponse struct {
	AccessToken string    `json:"access_token" example:"eyJhbGciOiJFZERTQSIsInR5cCI6IkpXVCJ9..."`
	TokenType   string    `json:"token_type" example:"Bearer"`
	ExpiresIn   int64     `json:"expires_in" example:"900"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// NewAccessTokenResponse dựng response từ access token và hai mốc iat / exp của nó.
func NewAccessTokenResponse(token string, issuedAt, expiresAt time.Time) AccessTokenResponse {
	return AccessTokenResponse{
		AccessToken: token, TokenType: "Bearer", ExpiresIn: int64(expiresAt.Sub(issuedAt).Seconds()), ExpiresAt: expiresAt,
	}
}
