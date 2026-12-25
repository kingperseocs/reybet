import { Body, Controller, Post } from '@nestjs/common';
import {
  ApiBadRequestResponse,
  ApiConflictResponse,
  ApiCreatedResponse,
  ApiOperation,
  ApiTags,
  ApiUnprocessableEntityResponse,
} from '@nestjs/swagger';
import { ErrorResponse } from '../../common/error.response';
import { RegisterUser } from '../application/register-user';
import { InvalidBirthDateError } from '../domain/users.errors';
import { RegisterUserRequest } from './register-user.request';
import { UserResponse } from './user.response';

@ApiTags('Usuarios')
@Controller('users')
export class UsersController {
  constructor(private readonly registerUser: RegisterUser) {}

  @Post()
  @ApiOperation({ summary: 'Registrar un usuario' })
  @ApiCreatedResponse({ type: UserResponse, description: 'Usuario creado.' })
  @ApiBadRequestResponse({ type: ErrorResponse, description: '`invalid_json`' })
  @ApiConflictResponse({ type: ErrorResponse, description: '`email_taken`, `document_taken`' })
  @ApiUnprocessableEntityResponse({
    type: ErrorResponse,
    description:
      '`invalid_document`, `invalid_name`, `invalid_email`, `invalid_phone`, `invalid_birth_date`, `underage`, `weak_password`',
  })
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

/** Acepta solo AAAA-MM-DD y fechas que existen: JavaScript convierte 2000-02-30 en 1 de marzo. */
function parseBirthDate(value: string): Date {
  const date = new Date(`${value}T00:00:00Z`);
  if (Number.isNaN(date.getTime()) || date.toISOString().slice(0, 10) !== value) {
    throw new InvalidBirthDateError();
  }
  return date;
}