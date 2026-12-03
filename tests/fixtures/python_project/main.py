from services.user_service import create_user, get_user
from services.email_service import send_welcome_email


def register_user(name: str, email: str):
    user = create_user(name, email)
    send_welcome_email(user)
    return user


def lookup_user(user_id: int):
    return get_user(user_id)


if __name__ == "__main__":
    user = register_user("Alice", "alice@example.com")
