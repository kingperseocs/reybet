import { BadRequestException } from "@nestjs/common";
import { ValidationError } from "class-validator";


export class InvalidBodyException extends BadRequestException {
    constructor(errors: ValidationError[]) {
        const fields = errors.map((e) =>  e.property).join(', ');
        super(`campos faltantes, deconocidos o de tipo incorrecto: ${fields}`)
    }
}

