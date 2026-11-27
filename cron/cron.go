package cron

import (
    "context"
    "encoding/json"
    "fmt"
    "log"
    "math/rand/v2"
    "smrp/model"
    "smrp/utils"
    "sync"
    "time"
    "uuid"

    "github.com/go-co-op/gocron/v2"
    "github.com/segmentio/kafka-go"
)

var (
    CronStatus string
    CronTask   gocron.Scheduler
    mPub       sync.Mutex
)

func CatchPanic(funcName string) {
    if err := recover(); err != nil {
        utils.LogInfo(fmt.Sprintf("recovered from panic -%s", funcName))
    }
}

func SetupCron() {
    InitCron()
}

func InitCron() {
    s, _ := gocron.NewScheduler()
    _, _ = s.NewJob(
        gocron.DurationJob(10*time.Second),
        gocron.NewTask(func() {
            defer CatchPanic("DoPublishMessage")
            DoPublishMessage()
        }),
    )

    CronTask = s
    StartCron()
}

func StartCron() {
    CronStatus = "RUNNING"
    CronTask.Start()
}

func StopCron() {
    if CronTask != nil {
        CronTask.StopJobs()
    }

    CronStatus = "STOP"
}

func ShutdownCron() {
    if CronTask != nil {
        CronTask.Shutdown()
    }
}

func DoPublishMessage() {
    mPub.Lock()
    defer mPub.Unlock()

    id := uuid.NewV4().String()
    quote := model.Quote{
        Id:    id,
        Price: int(rand.IntN(100) + 1),
    }
    payload, err := json.Marshal(quote)
    if err != nil {
        utils.LogError(fmt.Errorf("Failed to serialize quote: %v", err))
        return
    }
    
    err = utils.PublishMessage([]byte(id), payload)
    if err != nil {
        utils.LogError(fmt.Errorf("Failed to publish event to Kafka: %v", err))
        return
    }
}

func StartConsumer(ctx context.Context) {
    reader := kafka.NewReader(kafka.ReaderConfig{
        Brokers:  []string{utils.KafkaBroker},
        Topic:    utils.KafkaTopic,
        GroupID:  "quote-processing-group",
        MinBytes: 10e3, // 10KB
        MaxBytes: 10e6, // 10MB
    })
    defer reader.Close()

    log.Println("Kafka consumer started, listening for messages...")

    for {
		// ReadMessage blocks until a new message arrives or context is canceled
		msg, err := reader.ReadMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				log.Println("Shutting down Kafka consumer...")
				return
			}
			log.Printf("Error reading message: %v\n", err)
			continue
		}

		// Process the incoming message
		log.Printf("[Consumer] Received Quote | Key: %s | Value: %s | Partition: %d | Offset: %d\n",
			string(msg.Key), string(msg.Value), msg.Partition, msg.Offset)
	}
}
