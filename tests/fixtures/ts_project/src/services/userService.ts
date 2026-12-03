import { User } from '../models/User';

export function createUser(name: string, email: string): User {
    const user = new User(name, email);
    saveToDb(user);
    return user;
}

export function getUser(userId: number): User | null {
    return fetchFromDb(userId);
}

export function deleteUser(userId: number): boolean {
    const user = getUser(userId);
    if (user) {
        removeFromDb(userId);
        return true;
    }
    return false;
}

function saveToDb(user: User): void {}
function fetchFromDb(userId: number): User | null { return null; }
function removeFromDb(userId: number): void {}
