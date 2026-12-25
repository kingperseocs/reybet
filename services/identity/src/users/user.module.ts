import { Module } from '@nestjs/common';
import { getRepositoryToken, TypeOrmModule } from '@nestjs/typeorm';
import { Repository } from 'typeorm';
import { PasswordHasher, UserRepository } from './application/ports';
import { RegisterUser } from './application/register-user';
import { BcryptPasswordHasher } from './infrastructure/bcrypt-password-hasher';
import { TypeOrmUserRepository } from './infrastructure/typeorm-user.repository';
import { UserEntity } from './infrastructure/user.entity';
import { UsersController } from './presentation/users.controller';

@Module({
  imports: [TypeOrmModule.forFeature([UserEntity])],
  controllers: [UsersController],
  providers: [
    {
      provide: UserRepository,
      inject: [getRepositoryToken(UserEntity)],
      useFactory: (rows: Repository<UserEntity>) =>
        new TypeOrmUserRepository(rows),
    },
    {
      provide: PasswordHasher,
      useFactory: () => new BcryptPasswordHasher(),
    },
    {
      provide: RegisterUser,
      inject: [UserRepository, PasswordHasher],
      useFactory: (users: UserRepository, hasher: PasswordHasher) =>
        new RegisterUser(users, hasher),
    },
  ],
})
export class UsersModule {}
