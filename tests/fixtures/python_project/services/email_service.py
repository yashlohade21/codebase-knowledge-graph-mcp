from models.user import User


def send_welcome_email(user: User):
    email = compose_email(user.email, "Welcome!")
    deliver(email)


def send_notification(user: User, message: str):
    email = compose_email(user.email, message)
    deliver(email)


def compose_email(to: str, subject: str) -> dict:
    return {"to": to, "subject": subject}


def deliver(email: dict):
    pass
