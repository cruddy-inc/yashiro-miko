package domain

import "tsubaki/domain"

type SecretKeyLoader interface {
	Load() *domain.Reroll
}

type CurrencyLoader interface {
	Load() *domain.Currency
}
