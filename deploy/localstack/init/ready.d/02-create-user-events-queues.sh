#!/bin/bash
# Cola de avisos "usuario registrado": identity los envia y wallet los recibe.
set -euo pipefail

# 1) La DLQ primero: la cola principal necesita su ARN. Retencion de 14 dias.
DLQ_URL=$(awslocal sqs create-queue \
  --queue-name reybet-user-registered-dlq \
  --attributes MessageRetentionPeriod=1209600 \
  --query QueueUrl --output text)

DLQ_ARN=$(awslocal sqs get-queue-attributes \
  --queue-url "$DLQ_URL" \
  --attribute-names QueueArn \
  --query Attributes.QueueArn --output text)

# 2) La cola principal: tras 5 intentos fallidos, el mensaje pasa a la DLQ.
cat > /tmp/user-events-attrs.json <<EOF
{
  "VisibilityTimeout": "30",
  "RedrivePolicy": "{\"deadLetterTargetArn\":\"${DLQ_ARN}\",\"maxReceiveCount\":\"5\"}"
}
EOF

awslocal sqs create-queue \
  --queue-name reybet-user-registered \
  --attributes file:///tmp/user-events-attrs.json

echo "colas creadas: reybet-user-registered -> DLQ reybet-user-registered-dlq (maxReceiveCount=5)"