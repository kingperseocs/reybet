import { Body, Controller, Post } from '@nestjs/common';
import { RegisterUser } from '../application/register-user';
import { InvalidBirthDateError } from '../domain/users.errors';
import { RegisterUserRequest } from './register-user.request';
import { UserResponse } from './user.response';

@Controller('users')
export class UsersController {
  constructor(private readonly registerUser: RegisterUser) {}

  @Post()
  async register(@Body() body: RegisterUserRequest): Promise<UserResponse> {
    const user = await this.registerUser.execute({
      documentType: body.document_type,
      documentNumber: body.document_number,
      firstName: body.first_name,
      lastName: body.last_name,
      birthDate: parseBirthDate(body.birth_date),
      email: body.email,
      phone: body.phone,
      password: body.password,
    });
    return UserResponse.from(user);
  }
}

function parseBirthDate(value: string): Date {
  const date = new Date(`${value}T00:00:00Z`);
  if (
    Number.isNaN(date.getTime()) ||
    date.toISOString().slice(0, 10) !== value
  ) {
    throw new InvalidBirthDateError();
  }
  return date;
}
