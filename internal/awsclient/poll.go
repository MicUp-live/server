package awsclient

import (
	"context"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"micup.live/server/internal/logging"
)

// SQSPoller is the minimal SQS client subset needed for local queue polling.
type SQSPoller interface {
	ReceiveMessage(ctx context.Context, params *sqs.ReceiveMessageInput, optFns ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error)
	DeleteMessage(ctx context.Context, params *sqs.DeleteMessageInput, optFns ...func(*sqs.Options)) (*sqs.DeleteMessageOutput, error)
}

// PollSQS long-polls an SQS queue for local development, delivering each
// message to handle as a single-record SQSEvent and deleting on success.
func PollSQS(ctx context.Context, client SQSPoller, queueURL, workerName string, handle func(context.Context, events.SQSEvent) error) error {
	logger := logging.FromContext(ctx).With("worker", workerName)
	logger.Info("listening on queue", "queue_url", queueURL)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		out, err := client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
			QueueUrl:            &queueURL,
			MaxNumberOfMessages: 1,
			WaitTimeSeconds:     10,
		})
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			logger.Error("receive error", "error", err)
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(2 * time.Second):
			}
			continue
		}
		for _, msg := range out.Messages {
			msgID := aws.ToString(msg.MessageId)
			logger.Info("processing message", "message_id", msgID)
			event := events.SQSEvent{
				Records: []events.SQSMessage{
					{
						MessageId: msgID,
						Body:      aws.ToString(msg.Body),
					},
				},
			}
			if err := handle(ctx, event); err != nil {
				logger.Error("failed message", "message_id", msgID, "error", err)
				continue
			}
			if _, err := client.DeleteMessage(ctx, &sqs.DeleteMessageInput{
				QueueUrl:      &queueURL,
				ReceiptHandle: msg.ReceiptHandle,
			}); err != nil {
				logger.Error("delete message failed", "message_id", msgID, "error", err)
				continue
			}
			logger.Info("finished message", "message_id", msgID)
		}
	}
}
