package intercept

import "net/http"

type HttpDo interface {
	Do(req *http.Request) (*http.Response, error)
}

type HttpFunc func(req *http.Request) (*http.Response, error)

func (f HttpFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}
