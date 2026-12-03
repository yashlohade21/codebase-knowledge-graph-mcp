export interface UserData {
    name: string;
    email: string;
}

export class User {
    constructor(public name: string, public email: string) {}

    fullName(): string {
        return this.name;
    }

    toJSON(): UserData {
        return { name: this.name, email: this.email };
    }
}

export class Admin extends User {
    constructor(name: string, email: string, public role: string) {
        super(name, email);
    }

    permissions(): string[] {
        return ["read", "write", "admin"];
    }
}
