package upstream

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

var (
	ErrRequestError    = errors.New("request error")
	ErrProviderError   = errors.New("version provider error")
	ErrVersionNotFound = errors.New("upstream version not found")
)

// httpGet returns the response body on success. The caller must close it.
func httpGet(url string, headers map[string]string) (io.ReadCloser, error) {
	client := http.Client{}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: GET %s %s", ErrRequestError, url, err)
	}

	for header, value := range headers {
		req.Header.Set(header, value)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: GET %s %s", ErrRequestError, url, err)
	}
	if resp.StatusCode == http.StatusOK {
		return resp.Body, nil
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusInternalServerError {
		return nil, fmt.Errorf("%w: GET %s status %d", ErrProviderError, url, resp.StatusCode)
	}
	return nil, fmt.Errorf("%w: GET %s status %d", ErrVersionNotFound, url, resp.StatusCode)
}

func httpGetJSON(url string, target interface{}, headers map[string]string) error {
	body, err := httpGet(url, headers)
	if err != nil {
		return err
	}
	defer body.Close()
	return json.NewDecoder(body).Decode(target)
}
