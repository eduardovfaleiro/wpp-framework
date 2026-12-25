package wpp

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"
)

// retryDelays são as esperas entre uma tentativa e outra. A última é longa para
// aguentar uma queda curta da internet.
var retryDelays = []time.Duration{2 * time.Second, 10 * time.Second, time.Minute, 5 * time.Minute}

// errGaveUp marca o erro que já passou por todas as tentativas.
var errGaveUp = errors.New("gave up")

// retry chama do até dar certo ou acabarem as tentativas. Não insiste em erro que
// não tem conserto, nem depois que ctx é cancelado.
func retry(ctx context.Context, what string, do func() error) error {
	for _, delay := range retryDelays {
		err := do()
		if err == nil || ctx.Err() != nil || hopeless(err) {
			return err
		}
		log.Printf("%s: %v; trying again in %v", what, err, delay)
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	err := do()
	if err == nil || ctx.Err() != nil || hopeless(err) {
		return err
	}
	return fmt.Errorf("%w: %w", errGaveUp, err)
}

// hopeless diz se tentar de novo é inútil.
func hopeless(err error) bool {
	return errors.Is(err, errGaveUp) || errors.Is(err, ErrSendRefused) || errors.Is(err, ErrFileTooLarge)
}
