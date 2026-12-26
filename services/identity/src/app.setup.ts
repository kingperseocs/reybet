import { INestApplication, ValidationPipe } from '@nestjs/common';
import { ApiExceptionFilter } from './common/api-exception.filter';
import { InvalidBodyException } from './common/invalid-body.exception';

export function setupApp(app: INestApplication): void {
  app.useGlobalPipes(
    new ValidationPipe({
      whitelist: true,
      forbidNonWhitelisted: true, // campo desconocido = error, como DisallowUnknownFields en Go
      transform: true,
      exceptionFactory: (errors) => new InvalidBodyException(errors),
    }),
  );
  app.useGlobalFilters(new ApiExceptionFilter());
}