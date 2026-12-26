import { randomUUID } from 'node:crypto';
import { Module } from '@nestjs/common';
import { ConfigService } from '@nestjs/config';
import { getRepositoryToken, TypeOrmModule } from '@nestjs/typeorm';
import { Repository } from 'typeorm';
import { EnvironmentVariables } from '../config/env.validation';
import { BcryptPasswordHasher } from '../users/infrastructure/bcrypt-password-hasher';
import { TypeOrmUserRepository } from '../users/infrastructure/typeorm-user.repository';
import { UserEntity } from '../users/infrastructure/user.entity';
import { Login } from './application/login';
import { JwtTokenIssuer } from './infrastructure/jwt-token-issuer';
import { SigningKey } from './infrastructure/signing-key';
import { AuthController } from './presentation/auth.controller';
import { JwksController } from './presentation/jwks.controller';

@Module({
  imports: [TypeOrmModule.forFeature([UserEntity])],
  controllers: [AuthController, JwksController],
  providers: [
    {
      provide: SigningKey,
      inject: [ConfigService],
      useFactory: (config: ConfigService<EnvironmentVariables, true>) =>
        SigningKey.fromFile(
          config.get('JWT_PRIVATE_KEY_PATH', { infer: true }),
          config.get('JWT_KEY_ID', { infer: true }),
        ),
    },
    {
      provide: Login,
      inject: [getRepositoryToken(UserEntity), SigningKey],
      useFactory: async (rows: Repository<UserEntity>, key: SigningKey) => {
        const hasher = new BcryptPasswordHasher();
        const dummyHash = await hasher.hash(randomUUID());
        return new Login(
          new TypeOrmUserRepository(rows),
          hasher,
          new JwtTokenIssuer(key),
          dummyHash,
        );
      },
    },
  ],
})
export class AuthModule {}