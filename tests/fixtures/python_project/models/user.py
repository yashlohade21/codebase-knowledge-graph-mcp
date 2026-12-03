class User:
    def __init__(self, name: str, email: str):
        self.name = name
        self.email = email

    def full_name(self) -> str:
        return self.name

    def to_dict(self) -> dict:
        return {"name": self.name, "email": self.email}


class Admin(User):
    def __init__(self, name: str, email: str, role: str):
        super().__init__(name, email)
        self.role = role

    def permissions(self) -> list:
        return ["read", "write", "admin"]
