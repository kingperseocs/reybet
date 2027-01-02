#!/bin/bash
# Cola de avisos "partido creado": catalog los envia y betting los recibe.
set -euo pipefail

# 1) La DLQ primero: la cola principal necesita su ARN. Retencion de 14 dias.
DLQ_URL=$(awslocal sqs create-queue \
  --queue-name reybet-match-created-dlq \
  --attributes MessageRetentionPeriod=1209600 \
  --query QueueUrl --output text)

DLQ_ARN=$(awslocal sqs get-queue-attributes \
  --queue-url "$DLQ_URL" \
  --attribute-names QueueArn \
  --query Attributes.QueueArn --output text)

# 2) La cola principal: tras 5 intentos fallidos, el mensaje pasa a la DLQ.
cat > /tmp/match-events-attrs.json <<EOF
{
  "VisibilityTimeout": "30",
  "RedrivePolicy": "{\"deadLetterTargetArn\":\"${DLQ_ARN}\",\"maxReceiveCount\":\"5\"}"
}
EOF

awslocal sqs create-queue \
  --queue-name reybet-match-created \
  --attributes file:///tmp/match-events-attrs.json

echo "colas creadas: reybet-match-created -> DLQ reybet-match-created-dlq (maxReceiveCount=5)"