import { IsString } from 'class-validator';

export class RegisterUserRequest {
  @IsString()
  document_type!: string;

  @IsString()
  document_number!: string;

  @IsString()
  first_name!: string;

  @IsString()
  last_name!: string;

  @IsString()
  birth_date!: string;

  @IsString()
  email!: string;

  @IsString()
  phone!: string;

  @IsString()
  password!: string;
}