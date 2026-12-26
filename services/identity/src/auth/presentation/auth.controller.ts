import { Body, Controller, HttpCode, Post } from '@nestjs/common';
import {
  ApiBadRequestResponse,
  ApiForbiddenResponse,
  ApiOkResponse,
  ApiOperation,
  ApiTags,
  ApiUnauthorizedResponse,
} from '@nestjs/swagger';
import { ErrorResponse } from '../../common/error.response';
import { Login } from '../application/login';
import { LoginRequest, LoginResponse } from './login.dto';

@ApiTags('Autenticación')
@Controller('auth')
export class AuthController {
  constructor(private readonly loginUseCase: Login) {}

  /** POST /auth/login. Sin HttpCode, Nest respondería 201 a todo POST. */
  @Post('login')
  @HttpCode(200)
  @ApiOperation({ summary: 'Iniciar sesión' })
  @ApiOkResponse({ type: LoginResponse })
  @ApiBadRequestResponse({ type: ErrorResponse, description: '`invalid_json`' })
  @ApiUnauthorizedResponse({ type: ErrorResponse, description: '`invalid_credentials`' })
  @ApiForbiddenResponse({ type: ErrorResponse, description: '`account_inactive`' })
  async login(@Body() body: LoginRequest): Promise<LoginResponse> {
    const { token, expiresInSeconds } = await this.loginUseCase.execute(body.email, body.password);
    return { access_token: token, token_type: 'Bearer', expires_in: expiresInSeconds };
  }
}