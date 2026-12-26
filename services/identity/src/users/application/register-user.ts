import { randomUUID } from "crypto";
import { validatePassword } from "../domain/password";
import { NewUserParams, User, validateNewUser } from "../domain/user";
import { PasswordHasher, UserRepository } from "./ports";

export interface RegisterUserInput extends NewUserParams {
    password: string;
}

export class RegisterUser {
    constructor(
        private readonly users: UserRepository,
        private readonly hasher : PasswordHasher,
        private readonly now: () => Date = () => new Date(),
    ){} 

    async execute(input: RegisterUserInput): Promise<User> {
        const now = this.now();

        const {password, ...params} = input;
        const data = validateNewUser(params, now);
        validatePassword(password);
        
        const passwordHash = await this.hasher.hash(password)

        const user = User.register(data, randomUUID(), passwordHash, now)
        await this.users.create(user)
        return user;
    }
}