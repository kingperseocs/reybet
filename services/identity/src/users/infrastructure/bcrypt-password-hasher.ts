import { hash } from "bcrypt";
import { PasswordHasher } from "../application/ports";


export class BcryptPasswordHasher implements PasswordHasher {
    constructor(private readonly cost: number = 12){}

    hash(plain: string): Promise<string> {
        return hash(plain, this.cost) 
    }
}