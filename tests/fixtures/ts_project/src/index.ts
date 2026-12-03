import { createUser, getUser } from './services/userService';
import { sendWelcomeEmail } from './services/emailService';

export function registerUser(name: string, email: string) {
    const user = createUser(name, email);
    if (user) {
        sendWelcomeEmail(user);
    }
    return user;
}

export function lookupUser(userId: number) {
    return getUser(userId);
}
