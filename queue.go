package wpp

import (
	"log"
	"runtime/debug"
	"sync"
	"time"
)

// queue executa as tarefas de cada chat uma por vez e em ordem. Chats diferentes
// andam ao mesmo tempo, então um chat lento não atrasa os outros.
type queue struct {
	mu sync.Mutex
	// waiting guarda as tarefas na fila de cada chat. Enquanto a chave existe, há
	// uma goroutine cuidando do chat.
	waiting map[string][]func()
	working sync.WaitGroup // uma por chat em andamento
	closed  bool
}

func newQueue() *queue {
	return &queue{waiting: map[string][]func(){}}
}

// add põe a tarefa no fim da fila do chat e volta na hora, sem esperar por ela.
// Depois de close, a tarefa é ignorada.
func (q *queue) add(chatID string, task func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	tasks, working := q.waiting[chatID]
	q.waiting[chatID] = append(tasks, task)
	if !working {
		q.working.Go(func() { q.work(chatID) })
	}
}

// close para de aceitar tarefas e espera as que já entraram, no máximo por timeout.
func (q *queue) close(timeout time.Duration) {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()

	done := make(chan struct{})
	go func() {
		q.working.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		log.Printf("some chats did not finish in %v", timeout)
	}
}

// work cuida de um chat até a fila dele acabar.
func (q *queue) work(chatID string) {
	for {
		task, ok := q.next(chatID)
		if !ok {
			return
		}
		runSafely(chatID, task)
	}
}

// next tira a próxima tarefa da fila do chat. Se não há nenhuma, encerra o chat.
func (q *queue) next(chatID string) (task func(), ok bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	tasks := q.waiting[chatID]
	if len(tasks) == 0 {
		delete(q.waiting, chatID)
		return nil, false
	}
	q.waiting[chatID] = tasks[1:]
	return tasks[0], true
}

// runSafely impede que um panic na tarefa de um chat derrube o programa inteiro.
func runSafely(chatID string, task func()) {
	defer func() {
		if p := recover(); p != nil {
			log.Printf("chat %s: panic: %v\n%s", chatID, p, debug.Stack())
		}
	}()
	task()
}
