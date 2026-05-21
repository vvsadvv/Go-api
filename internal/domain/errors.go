package domain

type AppError struct {
	StatusCode int    `json:"-"`
	Code       string `json:"code"`
	Message    string `json:"message"`
}

func (e *AppError) Error() string {
	return e.Message
}

func NewBadRequest(code, message string) *AppError {
	return &AppError{StatusCode: 400, Code: code, Message: message}
}

func NewNotFound(code, message string) *AppError {
	return &AppError{StatusCode: 404, Code: code, Message: message}
}

func NewConflict(code, message string) *AppError {
	return &AppError{StatusCode: 409, Code: code, Message: message}
}
