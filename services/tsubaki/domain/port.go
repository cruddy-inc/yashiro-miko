package domain

import (
	"net/http"
)

type HttpDo interface {
	Do(req *http.Request) (*http.Response, error)
}

type CurrencyStorer interface {
	Store(curr *Currency)
}
