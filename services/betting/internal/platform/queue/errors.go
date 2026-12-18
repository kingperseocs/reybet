package queue

import "errors"

type permanentError struct {
	err error
}

func (e *permanentError) Error() string { return e.err.Error() }

// Unwrap permite errros.Is siga encontrando el error original que va adentro.
func (e *permanentError) Unwrap() error { return e.err }

// Permanent envuelve err para indicarle al Consumer que debe descartar el mensaje en lugar de dejarlo para reintentar
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}

// IsPermanent informa si err, o alguno de los errores que envuelve, fue mercado con Permanent.
func IsPermanent(err error) bool {
	var p *permanentError
	return errors.As(err, &p)
}
