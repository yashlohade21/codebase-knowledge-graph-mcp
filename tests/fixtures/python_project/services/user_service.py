from models.user import User


def create_user(name: str, email: str) -> User:
    user = User(name, email)
    save_to_db(user)
    return user


def get_user(user_id: int) -> User:
    return fetch_from_db(user_id)


def delete_user(user_id: int) -> bool:
    user = get_user(user_id)
    if user:
        remove_from_db(user_id)
        return True
    return False


def save_to_db(user: User):
    pass


def fetch_from_db(user_id: int):
    pass


def remove_from_db(user_id: int):
    pass
