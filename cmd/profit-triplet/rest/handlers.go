package main

type job struct {
    input util.Input
    done  chan error
}

func startQueue(process func(util.Input) error) chan job {
    queue := make(chan job, 16) // höchstens 16 wartende Aufträge

    go func() {
        for j := range queue {
            j.done <- process(j.input)
        }
    }()

    return queue
}

func submit(queue chan<- job, input util.Input) error {
    done := make(chan error, 1)
    queue <- job{input: input, done: done}
    return <-done
}
