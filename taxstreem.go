package taxstreem

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

type Client struct {
	SecretKey string
	BaseURL   string
	Flux      *FluxService
}

type FluxService struct {
	VatFiling *VatFilingService
}

type VatFilingService struct {
	client *Client
}

func NewClient(secretKey string, baseUrl string) *Client {
	if baseUrl == "" {
		baseUrl = "http://localhost:4000"
	}
	c := &Client{
		SecretKey: secretKey,
		BaseURL:   baseUrl,
	}
	c.Flux = &FluxService{
		VatFiling: &VatFilingService{client: c},
	}
	return c
}

func (s *VatFilingService) Batch(payload interface{}) (map[string]interface{}, error) {
	url := fmt.Sprintf("%s/v1/flux/vat-filing/batch", s.client.BaseURL)
	
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", url, bytes.NewBuffer(body))
	
	req.Header.Set("Authorization", "Bearer "+s.client.SecretKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result map[string]interface{}
	json.NewDecoder(resp.Body).Decode(&result)
	return result, nil
}