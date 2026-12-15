#!/bin/bash
# Crea las colas de SQS al arrancar LocalStack.
# set -e: si un comando falla, el script se detiene (no deja colas a medias).
set -euo pipefail

# 1) La DLQ primero: la cola principal necesita su ARN.
#    MessageRetentionPeriod=1209600 → 14 días (el máximo), para tener tiempo de revisar.
DLQ_URL=$(awslocal sqs create-queue \
  --queue-name reyperseobet-settlements-dlq \
  --attributes MessageRetentionPeriod=1209600 \
  --query QueueUrl --output text)

# 2) El ARN es el "nombre completo" de la cola en AWS. La RedrivePolicy lo pide.
DLQ_ARN=$(awslocal sqs get-queue-attributes \
  --queue-url "$DLQ_URL" \
  --attribute-names QueueArn \
  --query Attributes.QueueArn --output text)

# 3) Atributos de la cola principal en un archivo JSON (evita escapar comillas a mano).
#    RedrivePolicy: tras 5 recepciones sin DeleteMessage → mover a la DLQ.
cat > /tmp/settlements-attrs.json <<EOF
{
  "VisibilityTimeout": "30",
  "RedrivePolicy": "{\"deadLetterTargetArn\":\"${DLQ_ARN}\",\"maxReceiveCount\":\"5\"}"
}
EOF

# 4) La cola principal, con la política de redrive.
awslocal sqs create-queue \
  --queue-name reyperseobet-settlements \
  --attributes file:///tmp/settlements-attrs.json

echo "colas creadas: reyperseobet-settlements -> DLQ reyperseobet-settlements-dlq (maxReceiveCount=5)"