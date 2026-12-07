from sqlalchemy.ext.asyncio import (
    create_async_engine,
    async_sessionmaker,
    AsyncEngine,
    AsyncSession,
)

from contextlib import asynccontextmanager

from miko.core.settings import DatabaseSettings

settings = DatabaseSettings()

async_engine: AsyncEngine = create_async_engine(
    url=settings.async_pg,
    echo=False,
    pool_pre_ping=True,
    pool_recycle=1800,
    pool_size=10,
    max_overflow=20,
    )

AsyncSessionLocal = async_sessionmaker(
    bind=async_engine,
    class_=AsyncSession,
    expire_on_commit=False,
    autoflush=False
)

@asynccontextmanager
async def get_db_session():
    async with AsyncSessionLocal() as session:
        yield session

