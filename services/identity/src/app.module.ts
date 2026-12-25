import { Module } from '@nestjs/common';
import { ConfigModule, ConfigService } from '@nestjs/config';
import { TypeOrmModule } from '@nestjs/typeorm';
import { EnvironmentVariables, validateEnv } from './config/env.validation';
import { databaseOptions } from './database/database.options';
import { HealthModule } from './health/health.module';
import { UsersModule } from './users/user.module';


@Module({
  imports: [
    ConfigModule.forRoot({
      isGlobal: true,
      cache: true,
      validate: validateEnv,
    }),
    TypeOrmModule.forRootAsync({
      inject: [ConfigService],
      useFactory: (config: ConfigService<EnvironmentVariables, true>) =>
        databaseOptions(config.get('DATABASE_URL', { infer: true })),
    }),
    HealthModule,
    UsersModule,
  ],
})
export class AppModule {}
