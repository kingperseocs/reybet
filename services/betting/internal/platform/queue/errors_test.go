package queue_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/kingperseocs/reybet/services/betting/internal/platform/queue"
)

var errBase = errors.New("apuesta no encontrada")

func TestIsPermanent(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"un error normal no es permanente", errBase, false},
		{"marcado con Permanent sí lo es", queue.Permanent(errBase), true},
		{"sigue siéndolo aunque lo envuelvan con %w", fmt.Errorf("worker: %w", queue.Permanent(errBase)), true},
		{"nil no es permanente", nil, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := queue.IsPermanent(tt.err); got != tt.want {
				t.Errorf("IsPermanent() = %v, quiero %v", got, tt.want)
			}
		})
	}
}

func TestPermanent_ConservaElErrorOriginal(t *testing.T) {
	err := queue.Permanent(errBase)

	// Si falta Unwrap, errors.Is no encuentra el error de adentro.
	if !errors.Is(err, errBase) {
		t.Error("errors.Is debería encontrar el error original")
	}
	// Si Error() se llamara a sí mismo, este test terminaría en stack overflow.
	if err.Error() != errBase.Error() {
		t.Errorf("Error() = %q, quiero %q", err.Error(), errBase.Error())
	}
}

func TestPermanent_NilDevuelveNil(t *testing.T) {
	if err := queue.Permanent(nil); err != nil {
		t.Errorf("Permanent(nil) = %v, quiero nil", err)
	}
}
