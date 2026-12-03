import { User } from '../models/User';

export function sendWelcomeEmail(user: User): void {
    const email = composeEmail(user.email, "Welcome!");
    deliver(email);
}

export function sendNotification(user: User, message: string): void {
    const email = composeEmail(user.email, message);
    deliver(email);
}

function composeEmail(to: string, subject: string): object {
    return { to, subject };
}

function deliver(email: object): void {}
