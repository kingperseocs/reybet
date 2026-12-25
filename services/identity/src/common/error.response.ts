import { ApiProperty } from '@nestjs/swagger';

class ErrorDetail {
  @ApiProperty({
    example: 'document_take',
    description: 'Código estable, pensando para programas.',
  })
  code!: string;

  @ApiProperty({
    example: 'el documento ya tiene una cuenta',
    description: 'Texto para personas.',
  })
  message!: string;
}

export class ErrorResponse {
  @ApiProperty({ type: ErrorDetail })
  error!: ErrorDetail;
}