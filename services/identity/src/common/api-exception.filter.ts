import {
  ArgumentsHost,
  Catch,
  ExceptionFilter,
  HttpException,
  HttpStatus,
  Logger,
} from '@nestjs/common';
import type { Response } from 'express';
import { DomainError } from '../users/domain/users.errors';
import { InvalidBodyException } from './invalid-body.exception';

interface ApiError {
  status: number;
  code: string;
  message: string;
}

const STATUS_BY_CODE: Record<string, HttpStatus | undefined> = {
  email_taken: HttpStatus.CONFLICT,
  document_taken: HttpStatus.CONFLICT,
  invalid_credentials: HttpStatus.UNAUTHORIZED,
  account_inactive: HttpStatus.FORBIDDEN,
};

@Catch()
export class ApiExceptionFilter implements ExceptionFilter {
  private readonly logger = new Logger(ApiExceptionFilter.name);

  catch(exception: unknown, host: ArgumentsHost): void {
    const { status, code, message } = this.translate(exception);
    host
      .switchToHttp()
      .getResponse<Response>()
      .status(status)
      .json({ error: { code, message } });
  }

  private translate(exception: unknown): ApiError {
    if (exception instanceof DomainError) {
            const status = STATUS_BY_CODE[exception.code] ?? HttpStatus.UNPROCESSABLE_ENTITY;
      return { status, code: exception.code, message: exception.message };
    }

    if (exception instanceof InvalidBodyException) {
      return { status: 400, code: 'invalid_json', message: exception.message };
    }

    if (exception instanceof HttpException && exception.getStatus() < 500) {
      const status = exception.getStatus();
      switch (status) {
        case 400:
          return { status, code: 'invalid_json', message: 'el cuerpo debe ser un JSON válido' };
        case 404:
          return { status, code: 'not_found', message: 'ruta no encontrada' };
        default:
          return { status, code: 'request_error', message: 'no se pudo procesar la petición' };
      }
    }

    this.logger.error(exception instanceof Error ? exception.stack : exception);
    return {
      status: 500,
      code: 'internal_error',
      message: 'ocurrió un error interno, intenta más tarde',
    };
  }
}