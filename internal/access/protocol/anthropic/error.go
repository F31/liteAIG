package anthropic

type ErrorDetail struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}
type ErrorResponse struct {
	Type  string      `json:"type"`
	Error ErrorDetail `json:"error"`
}
