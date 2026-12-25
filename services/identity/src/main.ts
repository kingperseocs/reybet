import { Logger } from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import { NestFactory } from '@nestjs/core';
import { AppModule } from './app.module';
import { EnvironmentVariables } from './config/env.validation';
import { setupApp } from './app.setup';

async function bootstrap(): Promise<void> {
  const app = await NestFactory.create(AppModule);
  setupApp(app);

  // Permite apagar limpio con Ctrl+C o SIGTERM (cierra conexiones a la base).
  app.enableShutdownHooks();

  const config = app.get<ConfigService<EnvironmentVariables, true>>(ConfigService);
  const port = config.get('PORT', { infer: true });

  await app.listen(port);
  Logger.log(`Servicio identity escuchando en el puerto ${port}`, 'Bootstrap');
}

// Si el arranque falla, se registra el error y el proceso termina con código 1.
// Nunca se ignora: es el equivalente al "if err := run(); err != nil" de Go.
bootstrap().catch((err: unknown) => {
  Logger.error(err, 'Bootstrap');
  process.exit(1);
});