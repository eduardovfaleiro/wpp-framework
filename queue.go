package wpp

import (
	"log"
	"runtime/debug"
	"sync"
)

// queue executa as tarefas de cada chat uma por vez e em ordem. Chats diferentes
// andam ao mesmo tempo, então um chat lento não atrasa os outros.
type queue struct {
	mu sync.Mutex
	// waiting guarda as tarefas na fila de cada chat. Enquanto a chave existe, há
	// uma goroutine cuidando do chat.
	waiting map[string][]func()
}

func newQueue() *queue {
	return &queue{waiting: map[string][]func(){}}
}

// add põe a tarefa no fim da fila do chat e volta na hora, sem esperar por ela.
func (q *queue) add(chatID string, task func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	tasks, working := q.waiting[chatID]
	q.waiting[chatID] = append(tasks, task)
	if !working {
		go q.work(chatID)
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
