import {
  InvalidDocumentError,
  InvalidNameError,
  InvalidEmailError,
  InvalidPhoneError,
  InvalidBirthDateError,
  UnderageError,
} from './users.errors';

export const MIN_AGE = 18;

export const DOCUMENT_TYPES = ['DNI', 'CE', 'PASSPORT'] as const;
export type DocumentType = (typeof DOCUMENT_TYPES)[number];

export const USER_STATUSES = ['active', 'suspended', 'self_excluded'] as const;
export type UserStatus = (typeof USER_STATUSES)[number];

const DNI_REGEX = /^\d{8}$/;
const FOREIGN_DOC_REGEX = /^[A-Za-z0-9]{6,12}$/;
const PHONE_REGEX = /^9\d{8}$/;
const EMAIL_REGEX = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export interface NewUserParams {
  documentType: string;
  documentNumber: string;
  firstName: string;
  lastName: string;
  birthDate: Date;
  email: string;
  phone: string;
}

export interface ValidUserData {
  readonly documentType: DocumentType;
  readonly documentNumber: string;
  readonly firstName: string;
  readonly lastName: string;
  readonly birthDate: Date;
  readonly email: string;
  readonly phone: string;
}

export interface UserProps extends ValidUserData {
  readonly id: string;
  readonly passwordHash: string;
  readonly status: UserStatus;
  readonly createdAt: Date;
  readonly updatedAt: Date;
}

export function validateNewUser(p: NewUserParams, now: Date): ValidUserData {
  const documentNumber = p.documentNumber.trim();
  if (
    !isDocumentType(p.documentType) ||
    !isValidDocument(p.documentType, documentNumber)
  ) {
    throw new InvalidDocumentError();
  }

  const firstName = p.firstName.trim();
  const lastName = p.lastName.trim();
  if (firstName === '' || lastName === '') {
    throw new InvalidNameError();
  }

  const email = p.email.trim().toLowerCase();
  if (!EMAIL_REGEX.test(email)) {
    throw new InvalidEmailError();
  }

  const phone = p.phone.trim();
  if (!PHONE_REGEX.test(phone)) {
    throw new InvalidPhoneError();
  }

  if (Number.isNaN(p.birthDate.getTime())) {
    throw new InvalidBirthDateError();
  }
  if (!isAdult(p.birthDate, now)) {
    throw new UnderageError();
  }

  return {
    documentType: p.documentType,
    documentNumber,
    firstName,
    lastName,
    birthDate: p.birthDate,
    email,
    phone,
  };
}

export class User {
  private constructor(private readonly props: UserProps) {}

  static register(
    data: ValidUserData,
    id: string,
    passwordHash: string,
    now: Date,
  ): User {
    return new User({
      ...data,
      id,
      passwordHash,
      status: 'active',
      createdAt: now,
      updatedAt: now,
    });
  }

  static restore(props: UserProps): User {
    return new User(props);
  }

  get id(): string {
    return this.props.id;
  }
  get documentType(): DocumentType {
    return this.props.documentType;
  }
  get documentNumber(): string {
    return this.props.documentNumber;
  }
  get firstName(): string {
    return this.props.firstName;
  }
  get lastName(): string {
    return this.props.lastName;
  }
  get birthDate(): Date {
    return this.props.birthDate;
  }
  get email(): string {
    return this.props.email;
  }
  get phone(): string {
    return this.props.phone;
  }
  get passwordHash(): string {
    return this.props.passwordHash;
  }
  get status(): UserStatus {
    return this.props.status;
  }
  get createdAt(): Date {
    return this.props.createdAt;
  }
  get updatedAt(): Date {
    return this.props.updatedAt;
  }

  isActive(): boolean {
    return this.props.status === 'active';
  }
}

function isDocumentType(value: string): value is DocumentType {
  return (DOCUMENT_TYPES as readonly string[]).includes(value);
}

function isValidDocument(type: DocumentType, number: string): boolean {
  return type === 'DNI'
    ? DNI_REGEX.test(number)
    : FOREIGN_DOC_REGEX.test(number);
}

function isAdult(birthDate: Date, now: Date): boolean {
  const adultAt = new Date(birthDate.getTime());
  adultAt.setUTCFullYear(adultAt.getUTCFullYear() + MIN_AGE);
  return adultAt.getTime() <= now.getTime();
}
