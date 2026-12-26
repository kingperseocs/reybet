export abstract class DomainError extends Error {
    abstract readonly code: string;

    protected constructor(message: string ){
        super(message)
        this.name = new.target.name;
    }
}

export class InvalidDocumentError extends DomainError {
    readonly code = 'invalid_document'
    constructor(){
        super('document_invalid')
    }
}

export class InvalidNameError extends DomainError {
    readonly code = 'invalid_name';
    constructor() {
        super('nombre y apellido son obligatorios')
    }
}

export class InvalidEmailError extends DomainError {
    readonly code = 'invalid_email'
    constructor() {
        super('email inválido')
    }
}

export class InvalidPhoneError extends DomainError {
  readonly code = 'invalid_phone';
  constructor() {
    super('teléfono inválido');
  }
}

export class InvalidBirthDateError extends DomainError {
  readonly code = 'invalid_birth_date';
  constructor() {
    super('fecha de nacimiento inválida');
  }
}

export class UnderageError extends DomainError {
  readonly code = 'underage';
  constructor() {
    super('debes ser mayor de 18 años');
  }
}

export class EmailTakenError extends DomainError {
  readonly code = 'email_taken';
  constructor() {
    super('el email ya está registrado');
  }
}

export class DocumentTakenError extends DomainError {
  readonly code = 'document_taken';
  constructor() {
    super('el documento ya tiene una cuenta');
  }
}

export class WeakPasswordError extends DomainError {
  readonly code = 'weak_password';
  constructor() {
    super('la contraseña debe tener entre 8 y 72 caracteres');
  }
}